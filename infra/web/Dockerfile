# Shared build for the static web apps. Build context is the repo root;
# APP picks the folder under apps/ (liff or admin).
FROM node:22-alpine AS build
ARG APP
ARG VITE_LIFF_ID=""
ARG VITE_API_URL=""
ENV VITE_LIFF_ID=$VITE_LIFF_ID VITE_API_URL=$VITE_API_URL
WORKDIR /app
COPY apps/${APP}/package.json apps/${APP}/package-lock.json ./
RUN npm ci
COPY apps/${APP}/ ./
RUN npm run build

# Unprivileged nginx: runs as non-root on port 8080.
FROM nginxinc/nginx-unprivileged:1.29-alpine
# The base image lags behind Alpine's security fixes (Trivy: ~70 HIGH);
# take the fixed packages at build time, then drop back to the nginx user.
USER root
RUN apk upgrade --no-cache
USER 101
COPY infra/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 8080
