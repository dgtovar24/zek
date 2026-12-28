# Zek en Kubernetes

El operador mantiene un `Secret` de Kubernetes con los secretos de un entorno de Zek. Tus aplicaciones lo usan como cualquier otro, y cuando alguien cambia un valor en Zek, el clúster se entera solo.

El descifrado ocurre **dentro del clúster**. El operador pide los bloques cifrados con un Service Token y los abre con la última parte del token, que nunca envía. El servidor de Zek sigue sin ver nada.

## Instalar

Necesitas Kubernetes 1.29 o posterior (probado en 1.37 y 1.38) y permisos de administración del clúster.

```sh
kubectl apply -f https://github.com/dgtovar24/zek/releases/download/v1.1.0/zek_kubernetes.yaml
kubectl -n zek-operator rollout status deployment/zek-operator
```

Usa la misma versión que tu servidor, y actualiza los dos a la vez: si el operador es más nuevo, se detiene y lo dice. Ese archivo lleva la imagen fijada por contenido. [Comprueba su firma](verificar.md) antes de usarlo en producción. Desde el código, con tu propia imagen: `make image-operator`, súbela a tu registro, cambia `images` en `deploy/kubernetes/kustomization.yaml` y ejecuta `kubectl apply -k deploy/kubernetes`.

## Primer uso

**1. Crea un Service Token** de solo lectura para el entorno, en la web. Si limitas las IP, pon las de salida del clúster.

**2. Guárdalo en el clúster** junto a la dirección del servidor. Con el token en un archivo no queda en el historial de la terminal:

```sh
kubectl -n tienda create secret generic zek-prod \
  --from-literal=server=https://zek.tuempresa.com \
  --from-file=token=./zek_token
rm ./zek_token
```

Si tu servidor usa una autoridad propia (`ZEK_TLS=internal` o un certificado interno), añade `--from-file=ca.crt=./ca.crt`.

**3. Di qué quieres:**

```yaml
apiVersion: zek.dgtovar24.github.io/v1alpha1
kind: ZekSecret
metadata:
  name: tienda
  namespace: tienda
spec:
  credentialsSecret: zek-prod
```

```console
$ kubectl -n tienda get zeksecrets
NAME     ENTORNO       CLAVES   LISTO   MOTIVO   CAMBIÓ
tienda   tienda/prod   12       True    Synced   5s
```

**4. Úsalo.** El `Secret` se llama igual que el `ZekSecret`:

```yaml
containers:
  - name: web
    image: tienda
    envFrom:
      - secretRef: { name: tienda }
```

## Opciones

```yaml
spec:
  credentialsSecret: zek-prod
  refreshInterval: 1m             # de 10s a 24h
  target:                         # no se puede cambiar después
    name: tienda-tls              # por defecto, el nombre del ZekSecret
    type: kubernetes.io/tls       # por defecto, Opaque
  keys:                           # por defecto, todos con su nombre
    - { name: TLS_CERT, as: tls.crt }
    - { name: TLS_KEY, as: tls.key }
  restart:
    - { kind: Deployment, name: tienda }
```

- **`target.type`** admite `Opaque`, `kubernetes.io/tls`, `kubernetes.io/dockerconfigjson`, `kubernetes.io/basic-auth` y `kubernetes.io/ssh-auth`.
- **`restart`** reinicia cargas cuando cambia algún valor, porque un programa no ve las variables de entorno nuevas hasta que arranca otra vez. Admite `Deployment`, `StatefulSet` y `DaemonSet`. Necesita un permiso amplio que no viene activado: aplica `deploy/kubernetes/restart.yaml`. Si montas el `Secret` como volumen y tu programa vuelve a leer los archivos, no te hace falta.

## Cómo se comporta

- **Un fallo no toca lo que funciona.** Si el token caduca o Zek no responde, el `Secret` se queda como estaba y el `ZekSecret` pasa a `Listo: False`. Vigila esa condición: los Service Tokens duran un año como máximo.
- **Nunca pisa un `Secret` ajeno.** Si ya existe uno con ese nombre, avisa y no hace nada.
- **Deshace los cambios a mano** en el `Secret` que mantiene. La verdad está en Zek.
- **Resuelve las referencias.** Si un secreto contiene `${{OTRO}}`, el `Secret` recibe el valor final, también si `OTRO` no está en `spec.keys`.
- **Rotar la clave del entorno no lo detiene.** El mismo Service Token abre la clave nueva, y si los valores no cambian no se reinicia nada.
- **Borrar el `ZekSecret` borra su `Secret`.** Desinstalar el recurso (CRD) borra todos: si solo quieres parar el operador, reduce su `Deployment` a cero réplicas.
- **Preguntar no ensucia la auditoría.** Zek anota una lectura cuando entrega los datos: al arrancar el operador y cuando algo cambia, no en cada consulta.
- **Límite de peticiones.** Zek admite 300 por minuto desde una misma IP. Con más de unos 250 `ZekSecret` en un clúster, sube `refreshInterval`.

## Problemas habituales

`kubectl describe zeksecret NOMBRE` muestra el motivo y qué hacer. Los mensajes no incluyen valores, y solo nombran los secretos que ya aparecen en `spec.keys`.

| Motivo | Qué pasa |
| --- | --- |
| `CredentialsNotFound`, `InvalidCredentials` | Falta el `Secret` con `server` y `token`, o no está bien escrito |
| `TokenRejected` | El token caducó o se revocó, por ejemplo al sacar del entorno a quien lo creó. Crea otro y cámbialo en su `Secret` |
| `IntegrityError` | El token está mal copiado o alguien ha manipulado el servidor |
| `Rollback` | Zek ha devuelto una versión más antigua que la ya vista. Si alguien restauró una copia de seguridad, confírmalo con esa persona y reinicia el operador |
| `TargetExists` | Ya hay un `Secret` con ese nombre que no es de este `ZekSecret` |
| `BadReference` | Algún secreto usa `${{OTRO}}` y ese otro no existe, o se usan entre sí. Ábrelo en la web para ver cuál |
| `KeyNotFound`, `InvalidKeys`, `InvalidTarget`, `TooLarge` | Revisa `spec.keys`: un `Secret` admite 1 MiB y nombres con letras, números, `-`, `_` y `.` |
| `RestartFailed` | El `Secret` está al día, pero no se pudo reiniciar una carga |
| `ZekError`, `SyncFailed`, `KubernetesError` | El mensaje o el registro del operador dan el detalle |

Tras un fallo, el operador reintenta con esperas de 2 segundos a 5 minutos. Para no esperar después de cambiar el token: `kubectl -n zek-operator rollout restart deployment/zek-operator`.

## Qué protege y qué no

Al salir de Zek, los secretos quedan bajo las reglas de tu clúster:

- **Un `Secret` de Kubernetes no va cifrado de extremo a extremo.** Lo lee quien administre el clúster, quien pueda leer los `Secret` de ese espacio de nombres y quien pueda crear pods en él. Activa el [cifrado en reposo de etcd](https://kubernetes.io/docs/tasks/administer-cluster/encrypt-data/).
- **El Service Token está en el clúster**, y abre ese entorno entero. Usa uno por clúster y entorno, de solo lectura.
- **El operador puede leer y escribir todos los `Secret`** de los espacios de nombres que atiende. Kubernetes no permite limitarlo por etiqueta.
- **Quien pueda crear un `ZekSecret`** solo puede usar credenciales de su propio espacio de nombres.

Si no quieres que los valores pasen por un `Secret`, la alternativa es arrancar la aplicación con `zek run`, como en [Docker](ci.md#docker), con el token montado como archivo.

### Limitarlo a unos equipos

El permiso sobre todo el clúster viene de un solo `ClusterRoleBinding`. Cámbialo por uno en cada espacio de nombres:

```sh
kubectl delete clusterrolebinding zek-operator
for ns in tienda pagos; do
  kubectl -n "$ns" create rolebinding zek-operator \
    --clusterrole=zek-operator --serviceaccount=zek-operator:zek-operator
done
```

y dile al operador cuáles son, en los argumentos de su `Deployment`: `--namespaces=tienda,pagos`.

## Desarrollo

El código está en `cli/operator` y los manifiestos, en `deploy/kubernetes`. Usa la misma bóveda que la CLI ([por qué](adr/0016-operador-de-kubernetes.md)).

```sh
make test-operator   # contra el servidor de API de Kubernetes, sin clúster
make e2e-operator    # clúster de kind, servidor de Zek y manifiestos reales
make crd             # tras cambiar cli/operator/api
```
