/** Comandos listos para copiar. Ninguno lleva credenciales. */
export const install = {
  linux: `curl -fsSL https://github.com/dgtovar24/zek/releases/latest/download/zek_linux_amd64.tar.gz | tar -xz zek
sudo install -m 0755 zek /usr/local/bin/zek`,
  go: 'go install github.com/dgtovar24/zek/cli/cmd/zek@latest',
};

export const login = () => `zek login ${location.origin}`;
export const init = 'zek init';
export const run = (slug: string, command = 'npm run dev') => `zek run --env ${slug} -- ${command}`;

export const github = () => `name: Deploy
on:
  push:
    branches: [main]
permissions:
  contents: read
jobs:
  deploy:
    runs-on: ubuntu-latest
    env:
      ZEK_SERVER: ${location.origin}
      ZEK_TOKEN: \${{ secrets.ZEK_TOKEN }}
    steps:
      - uses: actions/checkout@v6
      - run: |
          curl -fsSL https://github.com/dgtovar24/zek/releases/latest/download/zek_linux_amd64.tar.gz | tar -xz zek
          sudo install -m 0755 zek /usr/local/bin/zek
      - run: zek run -- ./deploy.sh`;

export const gitlab = () => `# Guarda ZEK_TOKEN en Settings > CI/CD > Variables, como «Masked» y «Protected».
deploy:
  image: debian:stable-slim
  variables:
    ZEK_SERVER: ${location.origin}
  before_script:
    - apt-get update && apt-get install -y ca-certificates curl
    - curl -fsSL https://github.com/dgtovar24/zek/releases/latest/download/zek_linux_amd64.tar.gz | tar -xz -C /usr/local/bin zek
  script:
    - zek run -- ./deploy.sh`;

export const docker = () => `# Dockerfile: la imagen lleva la CLI, nunca los secretos.
FROM node:24-slim
ADD https://github.com/dgtovar24/zek/releases/latest/download/zek_linux_amd64.tar.gz /tmp/zek.tgz
RUN tar -xzf /tmp/zek.tgz -C /usr/local/bin zek && rm /tmp/zek.tgz
WORKDIR /app
COPY . .
ENV ZEK_SERVER=${location.origin}
ENTRYPOINT ["zek", "run", "--"]
CMD ["node", "server.js"]

# Al arrancar, el token llega como archivo y no aparece en «docker inspect»:
#   docker run --mount type=bind,src=./zek_token,dst=/run/secrets/zek_token,ro \\
#     -e ZEK_TOKEN_FILE=/run/secrets/zek_token mi-app`;
