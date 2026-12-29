FROM node:24.22.0-bookworm-slim@sha256:91acba91b842bec0bf7ea6f5e09c644c7ccad72c4996ed9616d861d1c7cd60d4 AS tooling

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit
COPY biome.json index.html account-deletion.html tsconfig.json vite.config.js ./
COPY src ./src
COPY tests ./tests

FROM tooling AS build
RUN npm run typecheck && npm run build

FROM tooling AS deletion-build
RUN npm run typecheck && npm run build -- --mode deletion-web

FROM scratch AS deletion-web
COPY --from=deletion-build /app/dist-deletion/account-deletion.html /
COPY --from=deletion-build /app/dist-deletion/assets/account-deletion-????????.js /assets/
COPY --from=deletion-build /app/dist-deletion/assets/account-deletion-????????.css /assets/

FROM caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0 AS deletion-gateway
COPY --from=deletion-web / /srv/deletion/

FROM nginx/nginx-unprivileged:1.30.6-alpine@sha256:44e74ca483234093081138b6d7b6f561d55557756a2deefc3a5056148defeb99 AS runtime

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /srv/admin
EXPOSE 8080
