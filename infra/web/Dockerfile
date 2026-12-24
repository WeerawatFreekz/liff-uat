# Shared build for the static web apps. Build context is the repo root;
# APP picks the folder under apps/ (liff, admin, vendor or site); VITE_WEB=1
# builds liff for the web (app.sluxpop.com), without LINE. The site takes its
# own nginx config (NGINX_CONF) and the addresses its buttons lead to.
FROM node:22-alpine AS build
ARG APP
ARG VITE_LIFF_ID=""
ARG VITE_API_URL=""
ARG VITE_WEB=""
ARG VITE_SITE_URL=""
ARG VITE_APP_URL=""
ARG VITE_VENDOR_URL=""
ARG VITE_ACCOUNT_URL=""
ARG VITE_ACCOUNT=""
ARG VITE_CONTACT_EMAIL=""
ARG VITE_CONTACT_LINE=""
ENV VITE_LIFF_ID=$VITE_LIFF_ID VITE_API_URL=$VITE_API_URL VITE_WEB=$VITE_WEB \
    VITE_SITE_URL=$VITE_SITE_URL VITE_APP_URL=$VITE_APP_URL VITE_VENDOR_URL=$VITE_VENDOR_URL \
    VITE_ACCOUNT_URL=$VITE_ACCOUNT_URL VITE_ACCOUNT=$VITE_ACCOUNT \
    VITE_CONTACT_EMAIL=$VITE_CONTACT_EMAIL VITE_CONTACT_LINE=$VITE_CONTACT_LINE
WORKDIR /src/apps/${APP}
COPY apps/${APP}/package.json apps/${APP}/package-lock.json ./
RUN npm ci
COPY apps/${APP}/ ./
# The customers' app is built with the API's list of texts.
COPY apps/api/internal/apptexts/texts.json /src/apps/api/internal/apptexts/
# The console draws the customers' app's icons (Homepage buttons).
COPY apps/liff/src/icons.json /src/apps/liff/src/
# ... and shows its share picture (SEO).
COPY apps/liff/public/og.png /src/apps/liff/public/
# ... and draws the same QR signs as the shops' back office.
COPY apps/vendor/src/sign.ts /src/apps/vendor/src/
RUN npm run build

# Unprivileged nginx: runs as non-root on port 8080.
FROM nginxinc/nginx-unprivileged:1.29-alpine
ARG APP
ARG NGINX_CONF=infra/web/nginx.conf
# The base image lags behind Alpine's security fixes (Trivy: ~70 HIGH);
# take the fixed packages at build time, then drop back to the nginx user.
USER root
RUN apk upgrade --no-cache
USER 101
COPY ${NGINX_CONF} /etc/nginx/conf.d/default.conf
COPY --from=build /src/apps/${APP}/dist /usr/share/nginx/html
EXPOSE 8080
