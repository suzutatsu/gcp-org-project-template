# syntax=docker/dockerfile:1
FROM node:26-slim

ENV NODE_ENV=production \
    HOST=0.0.0.0 \
    PORT=8080

WORKDIR /app

COPY --chown=node:node package.json server.mjs ./
COPY --chown=node:node lib ./lib
COPY --chown=node:node public ./public

USER node

EXPOSE 8080

CMD ["node", "server.mjs"]
