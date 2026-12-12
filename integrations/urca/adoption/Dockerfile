FROM scratch
ARG RELEASE_ID
ARG HOST_SHA256
LABEL org.pentagi.urca.release=$RELEASE_ID
LABEL org.pentagi.urca.host-sha256=$HOST_SHA256
LABEL org.opencontainers.image.title="PentAGI URCA local host"
LABEL org.opencontainers.image.licenses="MIT"
LABEL com.pentagi.version="ce"
COPY rootfs/ /
COPY pentagi /opt/pentagi/bin/pentagi
COPY fe/ /opt/pentagi/fe/
COPY licenses/ /opt/pentagi/licenses/
WORKDIR /opt/pentagi
USER 1000:1000
ENTRYPOINT ["/opt/pentagi/bin/pentagi"]
