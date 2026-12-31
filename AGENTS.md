# FormsNexus API

Backend de formularios para sitios estáticos, minimalista y open source. El usuario apunta su `<form>` a nuestro endpoint y el mensaje le llega por correo.

Dominio de producción: `formsnexus.com` (API en `api.formsnexus.com`).

Este archivo es la guía para cualquier agente de código (Claude Code, Cursor, Codex, Copilot) y para personas que colaboran. No crear copias por herramienta, como `CLAUDE.md` o `.cursorrules`.

## Los dos repos

- Este repo: API en Go y su infraestructura.
- Repo web: sitio en Nuxt (landing, documentación, registro y panel), publicado en Cloudflare Workers.

El contrato entre ambos es `openapi.yaml`, en la raíz de este repo. Todo cambio en la API lo actualiza en el mismo commit. Cada `type` de error debe tener su página en el repo web (`/problems/{type}`).

El DNS de `formsnexus.com` vive en Cloudflare, no en Route 53, así que CDK no puede crear los registros. Los agrega una persona a mano y se documentan en el README:

- Validación del certificado de ACM. El primer despliegue espera hasta que exista.
- `api.formsnexus.com` hacia el dominio de API Gateway, en modo "DNS only" (nube gris).
- DKIM, SPF y DMARC para SES.

CDK debe mostrar como outputs los valores que se necesiten.

## Objetivos, en orden

1. No perder ningún mensaje válido.
2. Costar casi nada con poco tráfico: solo servicios que cobran por uso.
3. Que una persona pueda mantenerlo sola.
4. Ser un ejemplo claro de Go y AWS serverless: código y README que otra persona entienda sin ayuda.

Si una función no ayuda a uno de estos objetivos, no se construye todavía.

## Stack

- API: Go, AWS Lambda (arm64, `provided.al2023`), API Gateway HTTP API.
- Datos: DynamoDB on-demand, una sola tabla, TTL activado.
- Correo: Amazon SES.
- Infraestructura: AWS CDK en Go. Nada se crea a mano en la consola, salvo lo que CDK no permita; eso se documenta en el README.
- CI/CD: GitHub Actions con OIDC. Sin llaves de AWS guardadas en GitHub.
- Herramientas: golangci-lint y mockery, con la versión fija en el repo.

No usar sin preguntar antes: VPC, NAT Gateway, RDS, ECS, WAF, Cognito, ni nada con costo fijo mensual.

## Ambientes

| | `dev` | `prod` |
|---|---|---|
| Rama | `dev` | `main` |
| Cuenta de AWS | `apps-dev`, compartida con otras apps | `formsnexus-prod`, solo de FormsNexus |
| Región | `us-west-2` | `us-east-1` |
| API | `api-dev.formsnexus.com` | `api.formsnexus.com` |
| SES | modo de prueba | acceso de producción |

- Todo recurso con nombre propio termina en su ambiente: `formsnexus-api-dev`, `formsnexus-api-prod`. Todos los que lo permiten llevan las etiquetas `app` y `environment`.
- Excepciones: la identidad de SES y el dominio de la API se llaman como su dominio.
- Cada ambiente tiene sus propios roles y su presupuesto. El de `dev` cuenta solo lo que lleva la etiqueta `app: formsnexus`, que se activa a mano en Facturación.
- La conexión OIDC con GitHub es una por cuenta. En `apps-dev` la comparten todas las apps, así que el stack de FormsNexus no puede ser su dueño.
- La cuenta principal de la organización solo lleva facturación y accesos: ahí no se despliega nada.
- Las personas entran con IAM Identity Center y los perfiles `apps-dev` y `formsnexus-prod`. Sin usuarios de IAM ni llaves permanentes.
- Las ramas de trabajo salen de `dev` y vuelven a `dev` con un PR. Otro PR lleva `dev` a `main`, con merge normal, sin squash.

## Flujo

```
<form> -> API Gateway -> Lambda api -> DynamoDB
                                          |
                                   DynamoDB Stream
                                          |
                                   Lambda notify -> SES -> correo del dueño
                                          |
                                   si falla: reintentos -> SQS DLQ -> alarma
```

`api` guarda y responde. `notify` manda el correo. Así, una falla de SES no pierde el mensaje. Los eventos de SES (entregado, rebotado) actualizan el estado del mensaje.

## API

Reglas generales:

- Semántica HTTP según RFC 9110. Errores según RFC 9457.
- Rutas con sustantivos en plural y minúsculas; la acción la da el método. Nunca `/submit`, `/getForms` ni `/createForm`.
- El código de estado dice si salió bien. Prohibidos en el body: `success`, `ok`, `status`, `code`, `message: "OK"` o envolver todo en `data`.
- No repetir en el body lo que ya dicen el código de estado, la URL o las cabeceras. Si no hay nada que agregar, el body va vacío.
- Campos JSON en `snake_case`. Fechas en RFC 3339, UTC.

### Recursos

| Método y ruta | Fase | Éxito |
|---|---|---|
| `POST /v1/forms/{form_id}/submissions` | 1 | `201` o `303` |
| `POST /v1/forms` | 2 | `201` |
| `GET /v1/forms/{form_id}/submissions` | 3 | `200` |
| `GET /v1/forms/{form_id}/submissions/{submission_id}` | 3 | `200` |
| `DELETE /v1/forms/{form_id}/submissions/{submission_id}` | 3 | `204` |

### Crear un mensaje

Acepta `application/json`, `application/x-www-form-urlencoded` y `multipart/form-data` (sin archivos).

El body contiene solo lo que escribió el visitante. Destinatario, asunto, dominios y URL de regreso son configuración del formulario, no de la petición. Dos campos tienen significado especial:

- `email`: si viene, debe ser válido y se usa como Reply-To. Vacío cuenta como si no viniera, porque los navegadores mandan también los campos opcionales sin llenar.
- `botcheck`: honeypot. Si viene lleno, responder igual que en un éxito y descartar.

Un mensaje sin ningún valor escrito responde `422`. Si el texto trae bytes que no son UTF-8, se reemplazan en lugar de rechazar el mensaje.

La respuesta de éxito depende de la cabecera `Accept`:

- Incluye `text/html` (envío nativo del navegador): `303 See Other` con `Location` a la URL de regreso del formulario, que es obligatoria al crearlo.
- Cualquier otro caso (`fetch`): `201 Created` con `Location` al mensaje creado y body vacío. El cliente revisa `response.ok`.

```http
POST /v1/forms/01JG8Z/submissions HTTP/1.1
Content-Type: application/json

{"name": "Ana", "email": "ana@example.com", "text": "Hola"}

HTTP/1.1 201 Created
Location: /v1/forms/01JG8Z/submissions/01JGA2
```

### Errores

`Content-Type: application/problem+json`, con `type` y `detail`. Se omiten `status` y `title`: son opcionales y repiten el código o el tipo. Si se pide `text/html`, una página simple con el mismo código de estado.

```http
HTTP/1.1 422 Unprocessable Content
Content-Type: application/problem+json

{
  "type": "https://formsnexus.com/problems/invalid-fields",
  "detail": "One or more fields are invalid.",
  "errors": [{"field": "email", "detail": "Must be a valid email address."}]
}
```

| Código | Cuándo |
|---|---|
| `400` | JSON o formulario mal formado |
| `403` | `Origin` no permitido, o `null` |
| `404` | El formulario no existe o está inactivo |
| `405` | Método no soportado, con cabecera `Allow` |
| `413` | Más de 32 KB |
| `415` | `Content-Type` no soportado |
| `422` | Campos inválidos, archivos o más de 50 campos |
| `429` | Cuota agotada, con `Retry-After` |
| `500` | Error interno, sin detalles técnicos |

### Notas de implementación

- Una sola ruta `$default` en API Gateway hacia la Lambda, y el enrutado con `http.ServeMux`. Así controlamos `404` y `405`.
- CORS se resuelve en la Lambda, porque los dominios permitidos cambian por formulario. No configurar CORS en API Gateway.
- Responder con `Vary: Accept, Origin`.
- `Location` identifica el mensaje desde la fase 1, aunque leerlo con `GET` llega en la fase 3 y requerirá autenticación.
- Los errores que genera el propio API Gateway (por ejemplo, su throttling) no usan nuestro formato. Documentarlo.

## Modelo de datos

| Entidad | PK | SK | Notas |
|---|---|---|---|
| Formulario | `FORM#<form_id>` | `META` | destinatario, asunto, URL de regreso, dominios permitidos, límite mensual (250 por defecto), activo |
| Mensaje | `FORM#<form_id>` | `SUB#<ulid>` | campos, estado de entrega (recibido, enviado, entregado, rebotado), TTL de 30 días |
| Uso mensual | `FORM#<form_id>` | `USAGE#<yyyy-mm>` | contador atómico |

## Reglas de seguridad

- El `form_id` se ve en el HTML de cualquiera; no es un secreto. La protección real es: dominios permitidos (cabecera `Origin`), cuota mensual por formulario, throttling en API Gateway y honeypot. `Origin` se puede falsificar fuera del navegador, por eso las cuotas son obligatorias.
- Una petición sin `Origin` se acepta: no viene de un navegador, y quien la manda podría falsificarlo igual.
- El destinatario sale siempre de la base de datos, nunca de la petición. Si no, seríamos un relay de spam.
- La URL de regreso sale de la base de datos, nunca de la petición. Así no hay redirecciones abiertas.
- Escapar todo el contenido en el correo HTML. Quitar saltos de línea en asunto y Reply-To.
- El remitente es siempre una dirección de `formsnexus.com`, nunca la del visitante.
- No escribir en logs el contenido de los mensajes ni los correos.
- Retención de logs: 14 días.
- IAM con permisos mínimos por Lambda.

## Fases

**Fase actual: 1, uso propio.** Las funciones de cada fase, y cuándo termina, están en `PRODUCT.md`. Leerlo antes de planear. Es un archivo local, fuera de git: si no existe, preguntar a quien mantiene el proyecto.

Trabajar solo en la fase actual. No adelantar trabajo de las siguientes. En la fase 1 no hay registro, login, panel ni IA. Los dominios permitidos son de la fase 1; Turnstile, de la 2.

## Estilo de Go

Seguir Effective Go al pie de la letra: https://go.dev/doc/effective_go. Leerlo antes de escribir código. En cada revisión, citar la sección cuando algo no la cumpla.

Lo que más se suele romper:

- `gofmt` siempre. Sin excepciones ni estilo propio.
- Paquetes: una palabra corta en minúsculas, sin guiones bajos. Nada de `utils`, `common` ni `helpers`.
- No repetir el paquete en el nombre: `form.Store`, no `form.FormStore`.
- Getters sin `Get`: `Owner()`, no `GetOwner()`.
- `MixedCaps`, también en constantes. Nunca `MAX_FIELDS`.
- Interfaces de un método con sufijo `-er`: `Notifier`, `Sender`.
- Comentario de documentación en todo lo exportado.
- Atender el error primero y retornar. Sin `else` después de un `return`.
- Nunca descartar un error con `_`. El texto indica su origen: `form: invalid email`.
- Sin `panic` para errores normales.
- Diseñar los tipos para que su valor cero sea útil.
- Goroutines solo si resuelven un problema real.

Effective Go es de 2009 y ya no se actualiza. En lo que no cubre (módulos, genéricos, `context`, errores con `%w`, `slog`), seguir Go Code Review Comments: https://go.dev/wiki/CodeReviewComments. Si los dos chocan, gana Effective Go.

## Estructura de carpetas

Seguir la guía oficial de Go para servidores: https://go.dev/doc/modules/layout. Los programas van en `cmd/` y todo lo demás en `internal/`. No usar `golang-standards/project-layout`: no es un estándar oficial y es demasiado para este proyecto.

```
formsnexus-api/
  go.mod
  Makefile        revisiones y CDK
  openapi.yaml
  cdk.json
  cmd/
    api/          Lambda que recibe los formularios
    notify/       Lambda que manda los correos
    delivery/     Lambda que recibe los eventos de SES
    formsctl/     comando para administrar formularios
    cdk/          app de CDK
  internal/
    form/         configuración de un formulario: dominios, cuota, destinatario
    submission/   reglas de un mensaje
    httpapi/      rutas, respuestas y errores HTTP
    dynamo/       almacenamiento en DynamoDB
    email/        armado y envío de correos
    infra/        stacks de CDK
```

- Cada `main.go` solo lee la configuración, conecta las piezas y arranca. La lógica vive en `internal/`. Excepción: los subcomandos de `formsctl`, que nadie más usa, van en archivos propios junto a su `main.go`.
- Los paquetes se nombran por lo que ofrecen, no por su tipo. Nada de `models`, `services`, `controllers`, `utils`, `pkg` ni `src`.
- `form` y `submission` no importan AWS ni HTTP. Los demás paquetes dependen de ellos, nunca al revés. `depguard` lo vigila.
- `httpapi`, `dynamo` y `email` no se importan entre sí; se conectan en `cmd/`. `infra` importa `dynamo` solo por los nombres de las llaves de la tabla.
- Las interfaces se definen en el paquete que las usa, no en el que las implementa.
- Las pruebas van junto al código, en `_test.go`.
- Los archivos se nombran por su contenido, en minúsculas. Un archivo por tema, no uno por tipo ni por función.
- Una carpeta se crea cuando tiene código que poner, no antes. Sin subcarpetas dentro de un paquete, salvo que haya una razón clara.

## Forma de trabajar

- Código, commits e identificadores en inglés. Conversación en español.
- Lógica de negocio separada de los handlers de Lambda y de los clientes de AWS, detrás de interfaces pequeñas. Sin más capas que esas.
- Pruebas unitarias tipo tabla para validación, cuotas, códigos de estado, formato de errores y armado del correo.
- Mocks generados con mockery y la plantilla `matryer`, que solo usa la librería estándar. Van en `mocks_test.go`, junto a la prueba, y solo para interfaces propias.
- Antes de dar algo por terminado: `make -j4 check`, que genera los mocks y ejecuta `gofmt -l .`, `go vet ./...`, golangci-lint, `go test ./...` y `cdk synth`.
- Nunca ejecutar `cdk deploy` ni `cdk destroy` a mano sin confirmación. Mostrar antes el `cdk diff`.
- GitHub Actions despliega en cada merge: `dev` en `us-west-2` y `main` en `us-east-1`. El `cdk diff` se muestra en el PR, y el merge es la confirmación. El primer despliegue de cada ambiente se hace a mano.
- Los despliegues oficiales los hace solo quien mantiene el proyecto. Verificar la cuenta con `aws sts get-caller-identity` antes de cualquier comando que la toque.
- Antes de agregar una dependencia, explicar por qué no basta la librería estándar o el SDK.
- El stack de cada ambiente incluye un presupuesto de AWS con alerta por correo a los 5 USD al mes.

## Open source

- Todo el código: Apache-2.0. Ejemplos y snippets para clientes: MIT.
- Las contribuciones entran con la misma licencia. No se pide CLA.
- No agregar dependencias GPL ni AGPL. Revisar la licencia de cada dependencia nueva. La regla cubre lo que entra en `go.mod`; una herramienta que solo revisa el código, como golangci-lint (GPL-3.0), se usa como programa aparte.
- Dependencias aceptadas además del SDK, CDK y `aws-lambda-go`: `oklog/ulid` (Apache-2.0), porque la librería estándar no trae ULID.
- El nombre y el logo de FormsNexus no están incluidos en la licencia.
- Nada de IDs de cuenta, correos personales ni secretos en el repo.
- Cualquiera debe poder desplegarlo en su propia cuenta de AWS siguiendo solo el README. Dominio, remitente y correos de alerta son configuración, nunca valores fijos.
