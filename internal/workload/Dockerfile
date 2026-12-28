# syntax=docker/dockerfile:1.7
ARG DOCKER_CLI_VERSION=29.10.2-cli
FROM docker:${DOCKER_CLI_VERSION}

ARG TTYD_VERSION=1.7.7-r0
ARG BASH_VERSION=5.3.9-r2
ARG NANO_VERSION=9.4-r0
ARG MICRO_VERSION=2.0.15-r7

# ttyd (Web-Terminal), bash sowie die Editoren nano und micro in expliziten Versionen installieren
RUN apk add --no-cache \
    "ttyd=${TTYD_VERSION}" \
    "bash=${BASH_VERSION}" \
    "nano=${NANO_VERSION}" \
    "micro=${MICRO_VERSION}"

WORKDIR /srv/stacks

# Startet das Web-Terminal mit Schreibzugriff (-W) auf Port 7681
CMD ["ttyd", "-W", "-p", "7681", "bash"]
