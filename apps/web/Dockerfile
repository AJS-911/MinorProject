FROM node:22-alpine AS deps
WORKDIR /app
COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci

FROM node:22-alpine AS build
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY apps/web/ ./
ARG NEXT_PUBLIC_API_URL
ARG NEXT_PUBLIC_MIRA_IDLE_SECONDS=30
ENV NEXT_PUBLIC_API_URL=$NEXT_PUBLIC_API_URL
ENV NEXT_PUBLIC_MIRA_IDLE_SECONDS=$NEXT_PUBLIC_MIRA_IDLE_SECONDS
RUN npm run build

FROM node:22-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production
ENV PORT=3000
ENV HOSTNAME=0.0.0.0
RUN addgroup -S mira && adduser -S mira -G mira
COPY --from=build --chown=mira:mira /app/public ./public
COPY --from=build --chown=mira:mira /app/.next/standalone ./
COPY --from=build --chown=mira:mira /app/.next/static ./.next/static
USER mira
EXPOSE 3000
CMD ["node", "server.js"]
