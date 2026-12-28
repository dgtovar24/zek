package crypto

import (
	"bytes"
	"crypto/ecdh"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// go test ./internal/crypto -update regenera los vectores. Solo debe hacerse al
// crear una versión nueva del protocolo: cambiar v1 deja datos ilegibles.
var update = flag.Bool("update", false, "regenera docs/crypto-vectors/v1.json")

const vectorsPath = "../../../docs/crypto-vectors/v1.json"

type hexBytes []byte

func (h hexBytes) MarshalText() ([]byte, error) { return []byte(hex.EncodeToString(h)), nil }
func (h *hexBytes) UnmarshalText(b []byte) (err error) {
	*h, err = hex.DecodeString(string(b))
	return err
}

type vectors struct {
	Comment  string `json:"comment"`
	Password []struct {
		Password   string   `json:"password"`
		Salt       hexBytes `json:"salt"`
		KDF        KDF      `json:"kdf"`
		MasterKey  hexBytes `json:"master_key"`
		AuthSecret hexBytes `json:"auth_secret"`
	} `json:"password"`
	Identity struct {
		Username    string   `json:"username"`
		Private     hexBytes `json:"private"`
		EncPublic   hexBytes `json:"enc_public"`
		SignPublic  hexBytes `json:"sign_public"`
		Signature   hexBytes `json:"identity_signature"`
		Fingerprint string   `json:"fingerprint"`
		MasterKey   hexBytes `json:"master_key"`
		Nonce       hexBytes `json:"nonce"`
		Wrapped     hexBytes `json:"wrapped_keys"`
		RecoveryKey hexBytes `json:"recovery_key"`
		RecoveryFmt string   `json:"recovery_formatted"`
		Recovery    hexBytes `json:"recovery_keys"`
	} `json:"identity"`
	Env struct {
		Org        uuid.UUID `json:"org_id"`
		Project    uuid.UUID `json:"project_id"`
		Env        uuid.UUID `json:"environment_id"`
		User       uuid.UUID `json:"user_id"`
		KeyVersion uint32    `json:"key_version"`
		Key        hexBytes  `json:"environment_key"`
		Ephemeral  hexBytes  `json:"ephemeral_private"`
		Nonce      hexBytes  `json:"nonce"`
		EphPublic  hexBytes  `json:"ephemeral_key"`
		Wrapped    hexBytes  `json:"ciphertext"`
		Signature  hexBytes  `json:"signature"`
	} `json:"env_wrap"`
	Secret struct {
		ID         uuid.UUID `json:"id"`
		Version    uint32    `json:"version"`
		Nonce      hexBytes  `json:"nonce"`
		Plaintext  string    `json:"plaintext"`
		Ciphertext hexBytes  `json:"ciphertext"`
	} `json:"secret"`
	Token struct {
		Token   string   `json:"token"`
		Bearer  string   `json:"bearer"`
		Nonce   hexBytes `json:"nonce"`
		Wrapped hexBytes `json:"wrapped_key"`
		Public  hexBytes `json:"enc_public_key"`
		KeySig  hexBytes `json:"key_signature"`
		NextKey hexBytes `json:"next_environment_key"`
		EphPriv hexBytes `json:"link_ephemeral_private"`
		LinkEph hexBytes `json:"link_ephemeral_key"`
		Link    hexBytes `json:"link_ciphertext"`
	} `json:"service_token"`
	Personal struct {
		Version   uint32   `json:"version"`
		Ephemeral hexBytes `json:"ephemeral_private"`
		Nonce     hexBytes `json:"nonce"`
		Plaintext string   `json:"plaintext"`
		EphPublic hexBytes `json:"ephemeral_key"`
		Sealed    hexBytes `json:"ciphertext"`
		Signature hexBytes `json:"signature"`
	} `json:"personal"`
	Note struct {
		Change     uuid.UUID `json:"change_id"`
		Nonce      hexBytes  `json:"nonce"`
		Plaintext  string    `json:"plaintext"`
		Ciphertext hexBytes  `json:"ciphertext"`
	} `json:"change_note"`
	Pin struct {
		Subject   uuid.UUID `json:"subject_id"`
		Verified  bool      `json:"verified"`
		Signature hexBytes  `json:"signature"`
	} `json:"pin"`
}

func seq(start byte, n int) hexBytes {
	b := make([]byte, n)
	for i := range b {
		b[i] = start + byte(i)
	}
	return b
}

func (v *vectors) fill(t *testing.T) {
	v.Comment = "Generado con: go test ./internal/crypto -update. Bytes en hexadecimal."
	for i := range v.Password {
		p := &v.Password[i]
		mk, as, err := DerivePassword(p.Password, p.Salt, p.KDF)
		check(t, err)
		p.MasterKey, p.AuthSecret = mk, as
	}
	i := &v.Identity
	id, err := parseIdentity(i.Private)
	check(t, err)
	pub := id.Public()
	i.EncPublic, i.SignPublic = pub.Enc, pub.Sign
	i.Signature = id.Sign(IdentityMessage(pub, i.Username))
	i.Fingerprint = Fingerprint(pub, i.Username)
	i.Wrapped = sealWith(i.MasterKey, i.Nonce, i.Private, Context("zek-v1-user-keys", []byte(i.Username)))
	i.RecoveryFmt = FormatRecoveryKey(i.RecoveryKey)
	i.Recovery = sealWith(Derive(i.RecoveryKey, nil, "zek-v1-recovery-enc"), i.Nonce, i.Private, Context("zek-v1-recovery-keys", []byte(i.Username)))

	e := &v.Env
	r := v.ref()
	eph, err := ecdh.X25519().NewPrivateKey(e.Ephemeral)
	check(t, err)
	env, err := sealTo(eph, e.Nonce, pub.Enc, e.Key, infoKeyWrap, r.wrapAAD(e.User))
	check(t, err)
	e.EphPublic, e.Wrapped = env.EphemeralKey, env.Ciphertext
	e.Signature = id.Sign(r.wrapMessage(e.User, pub.Enc, env))

	v.Secret.Ciphertext = sealWith(e.Key, v.Secret.Nonce, []byte(v.Secret.Plaintext), r.secretAAD(v.Secret.ID, v.Secret.Version))
	tok, err := ParseToken(v.Token.Token)
	check(t, err)
	v.Token.Bearer = tok.Bearer()
	v.Token.Wrapped = sealWith(tok.WrapKey, v.Token.Nonce, e.Key, r.tokenAAD(tok.PublicID))
	v.Token.Public = tok.PublicKey()
	v.Token.KeySig = id.Sign(r.TokenKeyMessage(tok.PublicKey(), tok.PublicID))
	next := r
	next.KeyVersion++
	eph, err = ecdh.X25519().NewPrivateKey(v.Token.EphPriv)
	check(t, err)
	link, err := sealTokenLink(eph, v.Token.Nonce, tok.PublicKey(), e.Key, v.Token.NextKey, next, tok.PublicID)
	check(t, err)
	v.Token.LinkEph, v.Token.Link = link.EphemeralKey, link.Ciphertext

	p := &v.Personal
	eph, err = ecdh.X25519().NewPrivateKey(p.Ephemeral)
	check(t, err)
	aad := r.personalAAD(e.User, p.Version)
	mine, err := sealTo(eph, p.Nonce, pub.Enc, []byte(p.Plaintext), infoPersonal, aad)
	check(t, err)
	p.EphPublic, p.Sealed = mine.EphemeralKey, mine.Ciphertext
	p.Signature = id.Sign(append(append(aad, mine.EphemeralKey...), mine.Ciphertext...))
	n := &v.Note
	n.Ciphertext = sealWith(e.Key, n.Nonce, []byte(n.Plaintext), Context("zek-v1-change-note", e.Org[:], e.Project[:], e.Env[:], n.Change[:], u32(e.KeyVersion)))
	v.Pin.Signature = id.Sign(PinMessage(e.User, v.Pin.Subject, pub, v.Pin.Verified))
}

func (v *vectors) ref() EnvRef {
	return EnvRef{v.Env.Org, v.Env.Project, v.Env.Env, v.Env.KeyVersion}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

const inputs = `{
 "password": [
  {"password":"correcto caballo batería grapa","salt":"000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f","kdf":{"memory_kib":65536,"iterations":3,"parallelism":1}},
  {"password":"ﬁ Ångström １２３ 🔐","salt":"ffeeddccbbaa99887766554433221100ffeeddccbbaa99887766554433221100","kdf":{"memory_kib":65536,"iterations":4,"parallelism":1}}
 ],
 "identity": {"username":"ana@acme"},
 "env_wrap": {"org_id":"01941f29-7c00-7000-8000-000000000001","project_id":"01941f29-7c00-7000-8000-000000000002","environment_id":"01941f29-7c00-7000-8000-000000000003","user_id":"01941f29-7c00-7000-8000-000000000004","key_version":7},
 "secret": {"id":"01941f29-7c00-7000-8000-000000000005","version":3,"plaintext":"{\"key\":\"DATABASE_URL\",\"value\":\"postgres://u:p@h/db?x=1&y=<ñ>\\nlínea 2\",\"tags\":[\"Database\"],\"comment\":\"\"}"},
 "service_token": {"token":"zek_st_0123456789abcdef0123456789abcdef.c2VjcmV0by1kZS1wcnVlYmEtc2VjcmV0by1kZS1wcnU.QEFCQ0RFRkdISUpLTE1OT1BRUlNUVVZXWFlaW1xdXl8"},
 "personal": {"version":2,"plaintext":"{\"values\":{\"DATABASE_URL\":\"postgres://localhost/mía\"}}"},
 "change_note": {"change_id":"01941f29-7c00-7000-8000-000000000007","plaintext":"Cambio de proveedor ñ"},
 "pin": {"subject_id":"01941f29-7c00-7000-8000-000000000006","verified":true}
}`

func load(t *testing.T) *vectors {
	raw, err := os.ReadFile(vectorsPath)
	check(t, err)
	v := new(vectors)
	check(t, json.Unmarshal(raw, v))
	return v
}

func TestVectors(t *testing.T) {
	want := new(vectors)
	if *update {
		check(t, json.Unmarshal([]byte(inputs), want))
		want.Identity.Private, want.Identity.MasterKey, want.Identity.Nonce, want.Identity.RecoveryKey = seq(1, 64), seq(100, 32), seq(200, 12), seq(60, 32)
		want.Env.Key, want.Env.Ephemeral, want.Env.Nonce = seq(150, 32), seq(33, 32), seq(10, 12)
		want.Secret.Nonce, want.Token.Nonce = seq(77, 12), seq(88, 12)
		want.Token.NextKey, want.Token.EphPriv = seq(180, 32), seq(65, 32)
		want.Personal.Ephemeral, want.Personal.Nonce, want.Note.Nonce = seq(97, 32), seq(120, 12), seq(140, 12)
		want.fill(t)
		b, err := json.MarshalIndent(want, "", "  ")
		check(t, err)
		check(t, os.WriteFile(vectorsPath, append(b, '\n'), 0o644))
	}
	want = load(t)
	got := load(t)
	got.fill(t) // recalcula todas las salidas a partir de las entradas
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(got)
	if !bytes.Equal(a, b) {
		t.Fatalf("los vectores no coinciden\n quiero %s\n tengo  %s", a, b)
	}

	// Y el sentido contrario: abrir lo que está escrito.
	id, err := OpenIdentity(want.Identity.MasterKey, want.Identity.Wrapped, want.Identity.Username)
	check(t, err)
	if !bytes.Equal(id.Public().Enc, want.Identity.EncPublic) {
		t.Fatal("identidad distinta")
	}
	rk, err := ParseRecoveryKey(strings.ToLower(want.Identity.RecoveryFmt))
	check(t, err)
	_, err = OpenRecoveryIdentity(rk, want.Identity.Recovery, want.Identity.Username)
	check(t, err)
	key, err := id.UnwrapEnvKey(&Envelope{want.Env.EphPublic, want.Env.Wrapped}, want.Env.Signature, want.Identity.SignPublic, want.ref(), want.Env.User)
	check(t, err)
	s, err := want.ref().OpenSecret(key, want.Secret.Ciphertext, want.Secret.ID, want.Secret.Version)
	check(t, err)
	if s.Key != "DATABASE_URL" {
		t.Fatalf("%+v", s)
	}
	tok, _ := ParseToken(want.Token.Token)
	if k, err := tok.OpenEnvKey(want.Token.Wrapped, want.ref()); err != nil || !bytes.Equal(k, key) {
		t.Fatal("token", err)
	}
	next := want.ref()
	next.KeyVersion++
	if k, err := tok.OpenLink(&Envelope{want.Token.LinkEph, want.Token.Link}, key, next); err != nil || !bytes.Equal(k, want.Token.NextKey) {
		t.Fatal("enlace", err)
	}
	mine, err := id.OpenPersonal(&Envelope{want.Personal.EphPublic, want.Personal.Sealed}, want.Personal.Signature, want.ref(), want.Env.User, want.Personal.Version)
	if err != nil || mine["DATABASE_URL"] != "postgres://localhost/mía" {
		t.Fatal(mine, err)
	}
}

// El enlace de una rotación exige el token y la clave anterior a la vez.
func TestTokenLinkNeedsBothSecrets(t *testing.T) {
	r := EnvRef{uuid.New(), uuid.New(), uuid.New(), 2}
	tok := &Token{"pub", "s", Random(32)}
	old, key := Random(32), Random(32)
	e, err := SealTokenLink(tok.PublicKey(), old, key, r, "pub")
	check(t, err)
	if k, err := tok.OpenLink(e, old, r); err != nil || !bytes.Equal(k, key) {
		t.Fatal(err)
	}
	if _, err := tok.OpenLink(e, Random(32), r); err == nil {
		t.Error("lo abre sin la clave anterior: el servidor podría colar la suya")
	}
	if _, err := (&Token{"pub", "s", Random(32)}).OpenLink(e, old, r); err == nil {
		t.Error("lo abre quien solo tiene la clave anterior")
	}
	r.KeyVersion = 3
	if _, err := tok.OpenLink(e, old, r); err == nil {
		t.Error("vale para otra versión")
	}
}

// El servidor conoce la clave pública de la persona, pero no puede firmar por ella.
func TestPersonalMustBeSigned(t *testing.T) {
	ana, eve := NewIdentity(), NewIdentity()
	r, user := EnvRef{uuid.New(), uuid.New(), uuid.New(), 1}, uuid.New()
	e, sig, err := ana.SealPersonal(map[string]string{"A": "1"}, r, user, 1)
	check(t, err)
	if v, err := ana.OpenPersonal(e, sig, r, user, 1); err != nil || v["A"] != "1" {
		t.Fatal(err)
	}
	if _, err := ana.OpenPersonal(e, sig, r, user, 2); err == nil {
		t.Error("aceptó otra versión")
	}
	forged, err := SealTo(ana.Public().Enc, []byte(`{"values":{"NODE_OPTIONS":"x"}}`), infoPersonal, r.personalAAD(user, 1))
	check(t, err)
	if _, err := ana.OpenPersonal(forged, eve.Sign(append(append(r.personalAAD(user, 1), forged.EphemeralKey...), forged.Ciphertext...)), r, user, 1); err == nil {
		t.Error("aceptó un bloque que no firmó ella")
	}
}

// Un servidor malicioso no puede mover ni rebobinar un secreto.
func TestSecretIsBoundToItsContext(t *testing.T) {
	r := EnvRef{uuid.New(), uuid.New(), uuid.New(), 2}
	key, id := Random(32), uuid.New()
	ct, err := r.SealSecret(key, id, 5, Secret{Key: "A", Value: "b"})
	check(t, err)
	if s, err := r.OpenSecret(key, ct, id, 5); err != nil || s.Value != "b" {
		t.Fatal(err)
	}
	cases := map[string]func() (EnvRef, uuid.UUID, uint32){
		"organización": func() (EnvRef, uuid.UUID, uint32) { x := r; x.Org = uuid.New(); return x, id, 5 },
		"proyecto":     func() (EnvRef, uuid.UUID, uint32) { x := r; x.Project = uuid.New(); return x, id, 5 },
		"entorno":      func() (EnvRef, uuid.UUID, uint32) { x := r; x.Env = uuid.New(); return x, id, 5 },
		"clave":        func() (EnvRef, uuid.UUID, uint32) { x := r; x.KeyVersion = 1; return x, id, 5 },
		"secreto":      func() (EnvRef, uuid.UUID, uint32) { return r, uuid.New(), 5 },
		"versión":      func() (EnvRef, uuid.UUID, uint32) { return r, id, 4 },
	}
	for name, f := range cases {
		x, i, v := f()
		if _, err := x.OpenSecret(key, ct, i, v); !errors.Is(err, ErrIntegrity) {
			t.Errorf("%s: el cambio pasó inadvertido", name)
		}
	}
	for i := range ct {
		bad := bytes.Clone(ct)
		bad[i] ^= 1
		if _, err := r.OpenSecret(key, bad, id, 5); !errors.Is(err, ErrIntegrity) {
			t.Fatalf("byte %d alterado sin detectar", i)
		}
	}
}

func TestWrapRejectsOtherSignersAndRecipients(t *testing.T) {
	ana, bob, eve := NewIdentity(), NewIdentity(), NewIdentity()
	r, user, key := EnvRef{uuid.New(), uuid.New(), uuid.New(), 1}, uuid.New(), Random(32)
	e, sig, err := ana.WrapEnvKey(key, r, user, bob.Public().Enc)
	check(t, err)
	if k, err := bob.UnwrapEnvKey(e, sig, ana.Public().Sign, r, user); err != nil || !bytes.Equal(k, key) {
		t.Fatal(err)
	}
	if _, err := bob.UnwrapEnvKey(e, sig, eve.Public().Sign, r, user); err == nil {
		t.Error("aceptó otra firma")
	}
	if _, err := eve.UnwrapEnvKey(e, sig, ana.Public().Sign, r, user); err == nil {
		t.Error("lo abrió otra persona")
	}
	if _, err := SealTo(make([]byte, 32), key, infoKeyWrap, nil); err == nil {
		t.Error("aceptó un punto de orden bajo")
	}
}

func TestRejectsWeakKDFAndTypos(t *testing.T) {
	if _, _, err := DerivePassword("x", Random(32), KDF{1024, 1, 1}); err == nil {
		t.Error("aceptó parámetros rebajados por el servidor")
	}
	s := []byte(FormatRecoveryKey(Random(32)))
	for i := 7; i < len(s); i++ {
		if s[i] == '-' {
			continue
		}
		c := s[i]
		if s[i] = 'A'; c == 'A' {
			s[i] = 'B'
		}
		if _, err := ParseRecoveryKey(string(s)); err == nil {
			t.Fatalf("no detectó la errata en la posición %d", i)
		}
		s[i] = c
	}
}
