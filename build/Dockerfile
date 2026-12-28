# syntax=docker/dockerfile:1.7
# ==============================================================================
# ContainerOS: Complete From-Source Multi-Stage ISO Builder (Always Latest Stable)
# Compiles musl-libc, libseccomp, iptables, krallin/tini, monolithic Linux kernel,
# runc, containerd, dockerd, and pure-Go PID 1 init from source, then packages a
# pure UEFI Direct-Boot (EFISTUB) Live ISO with NO GRUB, NO shell, and NO host docker CLI.
# ==============================================================================

ARG DEBIAN_BASE_IMAGE=debian:13.8-slim
ARG MUSL_VERSION=1.2.6
ARG LIBSECCOMP_VERSION=2.6.2
ARG IPTABLES_VERSION=1.8.13
ARG TINI_VERSION=v0.19.0
ARG E2FSPROGS_VERSION=v1.47.4
ARG LINUX_VERSION=7.3.11
ARG LINUX_FIRMWARE_VERSION=20261224
ARG RUNC_VERSION=v1.6.1
ARG CONTAINERD_VERSION=v2.4.4
ARG MOBY_VERSION=docker-v29.10.2
ARG GO_VERSION=1.27.5

# ------------------------------------------------------------------------------
# Stage 0: Modern build environment (Debian Trixie: GCC 14, OpenSSL 3, xorriso)
# ------------------------------------------------------------------------------
FROM ${DEBIAN_BASE_IMAGE} AS base-builder

ARG GO_VERSION

RUN apt-get update && apt-get install -y --no-install-recommends \
    autoconf \
    automake \
    bc \
    bison \
    build-essential \
    ca-certificates \
    cmake \
    cpio \
    curl \
    file \
    flex \
    git \
    gperf \
    libelf-dev \
    libssl-dev \
    libtool \
    mtools \
    pkg-config \
    xorriso \
    xz-utils \
    && rm -rf /var/lib/apt/lists/*

RUN curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" \
    | tar -C /usr/local -xzf -

ENV PATH="/usr/local/go/bin:/usr/local/musl/bin:${PATH}"
ENV GOPATH="/go"

# ------------------------------------------------------------------------------
# Stage 1: Compile musl-libc and static libseccomp from source
# ------------------------------------------------------------------------------
FROM base-builder AS musl-builder

ARG MUSL_VERSION
ARG LIBSECCOMP_VERSION

WORKDIR /src

# Build musl-libc from source (with Debian upstream mirror fallback if musl.libc.org is unreachable)
RUN (curl -fsSL -4 --connect-timeout 5 "https://musl.libc.org/releases/musl-${MUSL_VERSION}.tar.gz" -o musl.tar.gz \
      || curl -fsSL -4 --retry 3 "https://deb.debian.org/debian/pool/main/m/musl/musl_${MUSL_VERSION}.orig.tar.gz" -o musl.tar.gz) \
    && mkdir -p musl-src \
    && tar -xzf musl.tar.gz -C musl-src --strip-components=1 \
    && cd musl-src \
    && ./configure --prefix=/usr/local/musl --enable-wrapper=gcc \
    && make -j"$(nproc)" \
    && make install \
    && ln -sf /usr/local/musl/bin/musl-gcc /usr/local/bin/musl-gcc

# Provide Linux kernel UAPI headers to musl-gcc for building libseccomp, iptables & runc
RUN cp -rL /usr/include/linux /usr/local/musl/include/ \
    && cp -rL /usr/include/asm-generic /usr/local/musl/include/ \
    && (cp -rL /usr/include/x86_64-linux-gnu/asm /usr/local/musl/include/asm \
        || cp -rL /usr/include/asm /usr/local/musl/include/asm) \
    && test -f /usr/local/musl/include/asm/types.h

# Build libseccomp statically against musl-libc
RUN curl -fsSL "https://github.com/seccomp/libseccomp/releases/download/v${LIBSECCOMP_VERSION}/libseccomp-${LIBSECCOMP_VERSION}.tar.gz" -o libseccomp.tar.gz \
    && tar -xzf libseccomp.tar.gz \
    && cd "libseccomp-${LIBSECCOMP_VERSION}" \
    && CC=musl-gcc ./configure --prefix=/usr/local/musl --enable-static --disable-shared \
    && make -j"$(nproc)" \
    && make install

# ------------------------------------------------------------------------------
# Stage 2: Compile minimal monolithic Linux kernel from source (supports v6.x, v7.x, ...)
# ------------------------------------------------------------------------------
FROM base-builder AS kernel-builder

ARG LINUX_VERSION

WORKDIR /src
RUN MAJOR="${LINUX_VERSION%%.*}" \
    && curl -fsSL "https://cdn.kernel.org/pub/linux/kernel/v${MAJOR}.x/linux-${LINUX_VERSION}.tar.xz" -o linux.tar.xz \
    && tar -xJf linux.tar.xz \
    && rm -f linux.tar.xz

COPY build/kernel.config.fragment /src/kernel.config.fragment

RUN cd "linux-${LINUX_VERSION}" \
    && make x86_64_defconfig \
    && ./scripts/kconfig/merge_config.sh -m .config /src/kernel.config.fragment \
    && make olddefconfig \
    && grep -q '^CONFIG_EFI_STUB=y' .config \
    && grep -q '^CONFIG_CMDLINE_BOOL=y' .config \
    && grep -q '^CONFIG_FB_SIMPLE=y' .config \
    && grep -q '^CONFIG_EFI_EARLYCON=y' .config \
    && grep -q '^CONFIG_R8169=y' .config \
    && grep -q '^CONFIG_REALTEK_PHY=y' .config \
    && grep -q '^CONFIG_NETFILTER_XT_TARGET_MASQUERADE=y' .config \
    && grep -q '^CONFIG_NETFILTER_XT_MATCH_COMMENT=y' .config \
    && grep -q '^CONFIG_IP_NF_NAT=y' .config \
    && grep -q '^CONFIG_IP_NF_FILTER=y' .config \
    && grep -q '^CONFIG_BLK_DEV_NVME=y' .config \
    && grep -q '^CONFIG_EXT4_FS=y' .config \
    && make -j"$(nproc)" bzImage \
    && mkdir -p /out \
    && cp arch/x86/boot/bzImage /out/vmlinuz

# ------------------------------------------------------------------------------
# Stage 3: Compile runc from source (statically linked with musl + libseccomp)
# ------------------------------------------------------------------------------
FROM musl-builder AS runc-builder

ARG RUNC_VERSION

WORKDIR /src
RUN git clone --depth 1 --branch "${RUNC_VERSION}" https://github.com/opencontainers/runc.git \
    && cd runc \
    && mkdir -p /out \
    && PKG_CONFIG_PATH=/usr/local/musl/lib/pkgconfig \
       CGO_ENABLED=1 \
       CC=musl-gcc \
       go build -trimpath \
         -tags "seccomp netgo osusergo" \
         -ldflags "-s -w -extldflags '-static'" \
         -o /out/runc . \
    && file /out/runc

# ------------------------------------------------------------------------------
# Stage 3b: Compile iptables (xtables-legacy-multi) statically against musl-libc
# Enables full Docker bridge NAT, MASQUERADE, and -p port mapping
# ------------------------------------------------------------------------------
FROM musl-builder AS iptables-builder

ARG IPTABLES_VERSION

WORKDIR /src
RUN curl -fsSL "https://www.netfilter.org/projects/iptables/files/iptables-${IPTABLES_VERSION}.tar.xz" -o iptables.tar.xz \
    && tar -xJf iptables.tar.xz \
    && cd "iptables-${IPTABLES_VERSION}" \
    && CC=musl-gcc ./configure \
         --prefix=/usr \
         --enable-static \
         --disable-shared \
         --disable-nftables \
         --disable-connlabel \
         --disable-bpf-compiler \
         --disable-nfsynproxy \
         CFLAGS="-Os" \
    && make -j"$(nproc)" LDFLAGS="-all-static" \
    && mkdir -p /out \
    && cp iptables/xtables-legacy-multi /out/xtables-legacy-multi \
    && strip /out/xtables-legacy-multi \
    && file /out/xtables-legacy-multi \
    && file /out/xtables-legacy-multi | grep -q "statically linked"

# ------------------------------------------------------------------------------
# Stage 3c: Compile official krallin/tini (docker-init) statically against musl
# Enables standard Docker --init / Compose init: true without custom C/Go code
# ------------------------------------------------------------------------------
FROM musl-builder AS tini-builder

ARG TINI_VERSION

WORKDIR /src
RUN git clone --depth 1 --branch "${TINI_VERSION}" https://github.com/krallin/tini.git \
    && cd tini \
    && CC=musl-gcc cmake -DCMAKE_POLICY_VERSION_MINIMUM=3.5 -DCMAKE_C_FLAGS="-include libgen.h" . \
    && make -j"$(nproc)" tini-static \
    && mkdir -p /out \
    && cp tini-static /out/docker-init \
    && strip /out/docker-init \
    && file /out/docker-init

# ------------------------------------------------------------------------------
# Stage 3d: Compile e2fsprogs (mkfs.ext4) statically against musl-libc
# Enables optional one-time ext4 disk formatting from the :8888 setup UI
# ------------------------------------------------------------------------------
FROM musl-builder AS e2fsprogs-builder

ARG E2FSPROGS_VERSION

WORKDIR /src
RUN git clone --depth 1 --branch "${E2FSPROGS_VERSION}" https://github.com/tytso/e2fsprogs.git \
    && cd e2fsprogs \
    && CC=musl-gcc ./configure \
         --prefix=/usr \
         --disable-nls \
         --disable-defrag \
         --disable-debugfs \
         --disable-imager \
         --disable-resizer \
         --disable-fsck \
         --disable-e2initrd-helper \
         --disable-fuse2fs \
         --disable-uuidd \
         CFLAGS="-Os" \
         LDFLAGS="-static" \
    && make -j"$(nproc)" libs \
    && make -j"$(nproc)" -C misc mke2fs \
    && mkdir -p /out \
    && cp misc/mke2fs /out/mkfs.ext4 \
    && strip /out/mkfs.ext4 \
    && file /out/mkfs.ext4 \
    && file /out/mkfs.ext4 | grep -q "statically linked"

# ------------------------------------------------------------------------------
# Stage 4: Compile containerd & containerd-shim-runc-v2 from source (pure Go)
# ------------------------------------------------------------------------------
FROM base-builder AS containerd-builder

ARG CONTAINERD_VERSION

WORKDIR /src
RUN git clone --depth 1 --branch "${CONTAINERD_VERSION}" https://github.com/containerd/containerd.git \
    && cd containerd \
    && mkdir -p /out \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
       go build -trimpath \
         -tags "no_btrfs no_devmapper no_zfs no_aufs netgo osusergo" \
         -ldflags "-s -w" \
         -o /out/containerd ./cmd/containerd \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
       go build -trimpath \
         -tags "netgo osusergo" \
         -ldflags "-s -w" \
         -o /out/containerd-shim-runc-v2 ./cmd/containerd-shim-runc-v2 \
    && file /out/containerd /out/containerd-shim-runc-v2

# ------------------------------------------------------------------------------
# Stage 5: Compile dockerd & docker-proxy (Moby) from source (pure Go)
# ------------------------------------------------------------------------------
FROM base-builder AS moby-builder

ARG MOBY_VERSION

WORKDIR /src
RUN git clone --depth 1 --branch "${MOBY_VERSION}" https://github.com/moby/moby.git \
    && cd moby \
    && if [ ! -f go.mod ] && [ -f vendor.mod ]; then cp vendor.mod go.mod && cp vendor.sum go.sum; fi \
    && MODFLAG=""; if [ -d vendor ]; then MODFLAG="-mod=vendor"; fi \
    && mkdir -p /out \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
       go build -trimpath ${MODFLAG} \
         -tags "exclude_graphdriver_btrfs exclude_graphdriver_devicemapper exclude_graphdriver_zfs netgo osusergo" \
         -ldflags "-s -w" \
         -o /out/dockerd ./cmd/dockerd \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
       go build -trimpath ${MODFLAG} \
         -tags "netgo osusergo" \
         -ldflags "-s -w" \
         -o /out/docker-proxy ./cmd/docker-proxy \
    && file /out/dockerd /out/docker-proxy

# ------------------------------------------------------------------------------
# Stage 6: Compile ContainerOS pure-Go PID 1 init binary
# ------------------------------------------------------------------------------
FROM base-builder AS init-builder

WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN mkdir -p /out \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
       go build -trimpath -ldflags "-s -w" -o /out/init ./cmd/init \
    && file /out/init

# ------------------------------------------------------------------------------
# Stage 8b: Fetch pinned upstream Realtek rtl_nic firmware blobs
# ------------------------------------------------------------------------------
FROM base-builder AS firmware-builder

ARG LINUX_FIRMWARE_VERSION

RUN mkdir -p /out/rtl_nic \
    && git clone --depth 1 --branch "${LINUX_FIRMWARE_VERSION}" --sparse https://git.kernel.org/pub/scm/linux/kernel/git/firmware/linux-firmware.git /tmp/fw \
    && cd /tmp/fw \
    && git sparse-checkout set rtl_nic \
    && cp rtl_nic/*.fw /out/rtl_nic/ \
    && rm -rf /tmp/fw

# ------------------------------------------------------------------------------
# Stage 9: Assemble minimal rootfs (NO shell!) -> initramfs.cpio.gz -> Live ISO
# ------------------------------------------------------------------------------
FROM base-builder AS iso-builder

WORKDIR /build

# Create minimal rootfs directory layout (strictly no /bin/sh, no coreutils)
RUN mkdir -p /rootfs/usr/bin \
    /rootfs/usr/sbin \
    /rootfs/etc/ssl/certs \
    /rootfs/srv/stacks \
    /rootfs/lib/firmware/rtl_nic \
    /rootfs/proc \
    /rootfs/sys \
    /rootfs/dev \
    /rootfs/run \
    /rootfs/tmp \
    /rootfs/root \
    /rootfs/var/lib/containeros \
    /rootfs/var/lib/docker \
    /rootfs/var/lib/containerd

# Copy all from-source compiled static binaries into rootfs
COPY --from=init-builder       /out/init                     /rootfs/init
COPY --from=tini-builder       /out/docker-init              /rootfs/usr/bin/docker-init
COPY --from=runc-builder       /out/runc                     /rootfs/usr/bin/runc
COPY --from=iptables-builder   /out/xtables-legacy-multi     /rootfs/usr/sbin/xtables-legacy-multi
COPY --from=e2fsprogs-builder  /out/mkfs.ext4                /rootfs/usr/sbin/mkfs.ext4
COPY --from=containerd-builder /out/containerd               /rootfs/usr/bin/containerd
COPY --from=containerd-builder /out/containerd-shim-runc-v2  /rootfs/usr/bin/containerd-shim-runc-v2
COPY --from=moby-builder       /out/dockerd                  /rootfs/usr/bin/dockerd
COPY --from=moby-builder       /out/docker-proxy             /rootfs/usr/bin/docker-proxy
COPY --from=firmware-builder   /out/rtl_nic/                 /rootfs/lib/firmware/rtl_nic/
COPY build/terminal-image.tar                                /rootfs/var/lib/containeros/terminal-image.tar

# Copy Mozilla CA root certificates for HTTPS pulls and wire iptables symlinks
RUN cp /etc/ssl/certs/ca-certificates.crt /rootfs/etc/ssl/certs/ca-certificates.crt \
    && chmod 0755 /rootfs/init /rootfs/usr/bin/* /rootfs/usr/sbin/xtables-legacy-multi /rootfs/usr/sbin/mkfs.ext4 \
    && for cmd in iptables iptables-save iptables-restore ip6tables ip6tables-save ip6tables-restore; do \
         ln -sf xtables-legacy-multi "/rootfs/usr/sbin/${cmd}"; \
       done

# Sanity check: verify there is NO shell in /rootfs
RUN if [ -e /rootfs/bin/sh ] || [ -e /rootfs/bin/bash ] || [ -e /rootfs/usr/bin/sh ]; then \
      echo "ERROR: shell found in minimal rootfs!" >&2; exit 1; \
    fi

# Pack initramfs.cpio.gz
RUN mkdir -p /iso /out \
    && cd /rootfs \
    && find . -print0 | cpio --null -ov --format=newc 2>/dev/null | gzip -1 > /tmp/initramfs.cpio.gz

# Copy Linux EFISTUB kernel and build a pure UEFI Direct-Boot ISO (NO GRUB!)
COPY --from=kernel-builder /out/vmlinuz /tmp/vmlinuz

RUN SIZE_MB=$(( ( $(stat -c%s /tmp/vmlinuz) + $(stat -c%s /tmp/initramfs.cpio.gz) ) / 1048576 + 16 )) \
    && truncate -s "${SIZE_MB}M" /iso/efiboot.img \
    && mformat -i /iso/efiboot.img -F :: \
    && mmd -i /iso/efiboot.img ::/EFI ::/EFI/BOOT \
    && mcopy -i /iso/efiboot.img /tmp/vmlinuz ::/EFI/BOOT/BOOTX64.EFI \
    && mcopy -i /iso/efiboot.img /tmp/initramfs.cpio.gz ::/initramfs.cpio.gz \
    && xorriso -as mkisofs \
         -R -J -V "CONTAINEROS" \
         -e efiboot.img -no-emul-boot \
         -o /out/containeros.iso /iso \
    && ls -lh /tmp/vmlinuz /tmp/initramfs.cpio.gz /iso/efiboot.img /out/containeros.iso

# ------------------------------------------------------------------------------
# Stage 10: Export artifact (containeros.iso)
# ------------------------------------------------------------------------------
FROM scratch AS export
COPY --from=iso-builder /out/containeros.iso /containeros.iso
