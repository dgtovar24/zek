// Package cache guarda en Valkey todo lo efímero: sesiones opacas, límites de
// frecuencia, desafíos de un solo uso y marcas anti-replay de TOTP.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/valkey-io/valkey-go"

	"github.com/dgtovar24/zek/backend/internal/auth"
)

// ErrNotFound indica que la clave no existe o ha caducado.
var ErrNotFound = errors.New("no encontrado")

// Cache es el cliente de Valkey.
type Cache struct{ c valkey.Client }

// Session es una sesión autenticada. La clave en Valkey es el SHA-256 del token.
type Session struct {
	ID        uuid.UUID     `json:"id"`
	UserID    uuid.UUID     `json:"user_id"`
	CSRF      string        `json:"csrf"`
	MFA       bool          `json:"mfa"`
	Source    string        `json:"source"` // web o cli
	IP        string        `json:"ip"`
	UserAgent string        `json:"user_agent"`
	CreatedAt time.Time     `json:"created_at"`
	ExpiresAt time.Time     `json:"expires_at"`
	LastSeen  time.Time     `json:"last_seen"`
	Idle      time.Duration `json:"idle"`
}

// Open conecta con Valkey.
func Open(ctx context.Context, url string) (*Cache, error) {
	opt, err := valkey.ParseURL(url)
	if err != nil {
		return nil, errors.New("ZEK_VALKEY_URL no es válida")
	}
	opt.DisableCache = true
	for i := 0; ; i++ {
		c, err := valkey.NewClient(opt)
		if err == nil {
			return &Cache{c}, nil
		}
		if i == 30 || ctx.Err() != nil {
			return nil, errors.New("valkey no responde")
		}
		time.Sleep(time.Second)
	}
}

// Close cierra el cliente.
func (c *Cache) Close() { c.c.Close() }

// Ping comprueba la conexión.
func (c *Cache) Ping(ctx context.Context) error { return c.c.Do(ctx, c.c.B().Ping().Build()).Error() }

func sessionKey(hash string) string  { return "zek:sess:" + hash }
func indexKey(user uuid.UUID) string { return "zek:user-sess:" + user.String() }
func (s *Session) ttl() time.Duration {
	left := time.Until(s.ExpiresAt)
	if s.Idle > 0 && s.Idle < left {
		return s.Idle
	}
	return left
}

// CreateSession guarda la sesión y devuelve el token opaco para el cliente.
func (c *Cache) CreateSession(ctx context.Context, s *Session) (string, error) {
	token := auth.RandomToken()
	s.ID = uuid.Must(uuid.NewV7())
	s.CSRF = auth.RandomToken()
	hash := auth.HashToken(token)
	if err := c.saveSession(ctx, hash, s); err != nil {
		return "", err
	}
	for _, r := range c.c.DoMulti(ctx,
		c.c.B().Hset().Key(indexKey(s.UserID)).FieldValue().FieldValue(s.ID.String(), hash).Build(),
		c.c.B().Expire().Key(indexKey(s.UserID)).Seconds(31*24*3600).Build(),
	) {
		if r.Error() != nil {
			return "", r.Error()
		}
	}
	return token, nil
}

func (c *Cache) saveSession(ctx context.Context, hash string, s *Session) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	ttl := s.ttl()
	if ttl <= 0 {
		return ErrNotFound
	}
	return c.c.Do(ctx, c.c.B().Set().Key(sessionKey(hash)).Value(string(b)).Px(ttl).Build()).Error()
}

func (c *Cache) load(ctx context.Context, hash string) (*Session, error) {
	b, err := c.c.Do(ctx, c.c.B().Get().Key(sessionKey(hash)).Build()).AsBytes()
	if valkey.IsValkeyNil(err) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	s := new(Session)
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	if time.Now().After(s.ExpiresAt) {
		return nil, ErrNotFound
	}
	return s, nil
}

// touchScript solo reescribe la sesión si sigue existiendo, para no resucitar
// una sesión revocada mientras se atendía otra petición.
var touchScript = valkey.NewLuaScript(`return redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2], 'XX')`)

// Session busca la sesión de un token y renueva su ventana de inactividad.
func (c *Cache) Session(ctx context.Context, token string) (*Session, error) {
	hash := auth.HashToken(token)
	s, err := c.load(ctx, hash)
	if err != nil {
		return nil, err
	}
	if time.Since(s.LastSeen) > time.Minute {
		s.LastSeen = time.Now().UTC()
		b, err := json.Marshal(s)
		if err != nil {
			return nil, err
		}
		err = touchScript.Exec(ctx, c.c, []string{sessionKey(hash)}, []string{string(b), strconv.FormatInt(s.ttl().Milliseconds(), 10)}).Error()
		if err != nil && !valkey.IsValkeyNil(err) {
			return nil, err
		}
	}
	return s, nil
}

// Sessions lista las sesiones vivas de un usuario.
func (c *Cache) Sessions(ctx context.Context, user uuid.UUID) ([]*Session, error) {
	index, err := c.c.Do(ctx, c.c.B().Hgetall().Key(indexKey(user)).Build()).AsStrMap()
	if err != nil {
		return nil, err
	}
	out := []*Session{}
	for id, hash := range index {
		s, err := c.load(ctx, hash)
		if errors.Is(err, ErrNotFound) {
			_ = c.c.Do(ctx, c.c.B().Hdel().Key(indexKey(user)).Field(id).Build()).Error()
			continue
		} else if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// RevokeSession elimina una sesión concreta de un usuario.
func (c *Cache) RevokeSession(ctx context.Context, user, id uuid.UUID) error {
	hash, err := c.c.Do(ctx, c.c.B().Hget().Key(indexKey(user)).Field(id.String()).Build()).ToString()
	if valkey.IsValkeyNil(err) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	for _, r := range c.c.DoMulti(ctx,
		c.c.B().Del().Key(sessionKey(hash)).Build(),
		c.c.B().Hdel().Key(indexKey(user)).Field(id.String()).Build(),
	) {
		if r.Error() != nil {
			return r.Error()
		}
	}
	return nil
}

// RevokeAll elimina todas las sesiones de un usuario salvo keep.
func (c *Cache) RevokeAll(ctx context.Context, user, keep uuid.UUID) error {
	list, err := c.Sessions(ctx, user)
	if err != nil {
		return err
	}
	for _, s := range list {
		if s.ID == keep {
			continue
		}
		if err := c.RevokeSession(ctx, user, s.ID); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// Put guarda un valor efímero.
func (c *Cache) Put(ctx context.Context, kind, id string, v any, ttl time.Duration) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.c.Do(ctx, c.c.B().Set().Key("zek:"+kind+":"+id).Value(string(b)).Px(ttl).Build()).Error()
}

// Take lee y borra un valor efímero en una sola operación (un solo uso).
func (c *Cache) Take(ctx context.Context, kind, id string, v any) error {
	return c.read(c.c.Do(ctx, c.c.B().Getdel().Key("zek:"+kind+":"+id).Build()), v)
}

// Peek lee un valor efímero sin consumirlo.
func (c *Cache) Peek(ctx context.Context, kind, id string, v any) error {
	return c.read(c.c.Do(ctx, c.c.B().Get().Key("zek:"+kind+":"+id).Build()), v)
}

func (c *Cache) read(r valkey.ValkeyResult, v any) error {
	b, err := r.AsBytes()
	if valkey.IsValkeyNil(err) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Once devuelve true solo la primera vez que se ve id dentro del plazo.
func (c *Cache) Once(ctx context.Context, kind, id string, ttl time.Duration) (bool, error) {
	err := c.c.Do(ctx, c.c.B().Set().Key("zek:"+kind+":"+id).Value("1").Nx().Px(ttl).Build()).Error()
	if valkey.IsValkeyNil(err) {
		return false, nil
	}
	return err == nil, err
}

// Ventana deslizante exacta: conserva la marca de tiempo de cada petición.
var limitScript = valkey.NewLuaScript(`
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
local window = tonumber(ARGV[1])
redis.call('ZREMRANGEBYSCORE', KEYS[1], 0, now - window)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[2]) then
  local first = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
  return tonumber(first[2]) + window - now
end
redis.call('ZADD', KEYS[1], now, ARGV[3])
redis.call('PEXPIRE', KEYS[1], window)
return 0`)

// Allow aplica un límite de frecuencia. Devuelve cuánto hay que esperar, o 0.
func (c *Cache) Allow(ctx context.Context, name string, limit int, window time.Duration) (time.Duration, error) {
	ms, err := limitScript.Exec(ctx, c.c, []string{"zek:rate:" + name},
		[]string{strconv.FormatInt(window.Milliseconds(), 10), strconv.Itoa(limit), uuid.NewString()}).AsInt64()
	return time.Duration(ms) * time.Millisecond, err
}

const (
	freeFailures = 5
	maxBackoff   = 15 * time.Minute
)

// Fail anota un fallo de autenticación y, a partir del quinto consecutivo,
// bloquea con retardo exponencial.
func (c *Cache) Fail(ctx context.Context, id string) error {
	n, err := c.c.Do(ctx, c.c.B().Incr().Key("zek:fail:"+id).Build()).AsInt64()
	if err != nil {
		return err
	}
	if err := c.c.Do(ctx, c.c.B().Expire().Key("zek:fail:"+id).Seconds(3600).Build()).Error(); err != nil {
		return err
	}
	if n < freeFailures {
		return nil
	}
	wait := min(30*time.Second<<min(n-freeFailures, 10), maxBackoff)
	return c.c.Do(ctx, c.c.B().Set().Key("zek:block:"+id).Value("1").Px(wait).Build()).Error()
}

// Blocked devuelve cuánto falta para poder volver a intentarlo.
func (c *Cache) Blocked(ctx context.Context, id string) (time.Duration, error) {
	ms, err := c.c.Do(ctx, c.c.B().Pttl().Key("zek:block:"+id).Build()).AsInt64()
	if err != nil || ms <= 0 {
		return 0, err
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// Clear olvida los fallos tras una autenticación correcta.
func (c *Cache) Clear(ctx context.Context, id string) error {
	return c.c.Do(ctx, c.c.B().Del().Key("zek:fail:"+id, "zek:block:"+id).Build()).Error()
}

// MarkMFA anota que la sesión actual ya superó el segundo factor.
func (c *Cache) MarkMFA(ctx context.Context, token string) error {
	hash := auth.HashToken(token)
	s, err := c.load(ctx, hash)
	if err != nil {
		return err
	}
	s.MFA = true
	return c.saveSession(ctx, hash, s)
}
