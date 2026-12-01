FROM node:22.21.1-bookworm-slim AS node
FROM maven:3.9.11-eclipse-temurin-17 AS maven
FROM tomcat:10.1.48-jdk17-temurin AS servlet
FROM mcr.microsoft.com/playwright/python:v1.56.0-noble@sha256:a7f6cf3ae520c9d670ad956572c13747ed5abdbba5123a01526f873ed1662528

ARG TARGETARCH
ENV LANG=C.UTF-8
ENV JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64
ENV PATH="/opt/maven/bin:/opt/mysql/bin:$PATH"
ENV LD_LIBRARY_PATH="/opt/mysql/lib/private:/opt/mysql/lib"
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules/ /usr/local/lib/node_modules/
COPY --from=maven /usr/share/maven /opt/maven
COPY --from=servlet /usr/local/tomcat /opt/tomcat
RUN test "$TARGETARCH" = amd64 && apt-get update && apt-get install --no-install-recommends -y \
       ca-certificates curl libaio1t64 libncurses6 libnuma1 openjdk-17-jdk-headless sqlite3 xz-utils \
    && rm -rf /var/lib/apt/lists/* \
    && ln -s /usr/local/lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
    && ln -s /usr/lib/x86_64-linux-gnu/libaio.so.1t64 /usr/local/lib/libaio.so.1 && ldconfig
RUN mkdir -p /opt/mysql && curl --fail --silent --show-error --location \
      https://cdn.mysql.com/Downloads/MySQL-8.4/mysql-8.4.13-linux-glibc2.28-x86_64-minimal.tar.xz -o /tmp/mysql.tar.xz \
    && tar -xJf /tmp/mysql.tar.xz --strip-components=1 -C /opt/mysql \
    && rm /tmp/mysql.tar.xz && mysqld --version
RUN python -m pip install --no-cache-dir playwright==1.56.0 PyMySQL[rsa]==1.1.2 bcrypt==4.3.0
COPY internal/curriculum/starter-files/ /opt/starters/
RUN mkdir -p /opt/cache/maven /opt/cache/npm \
    && mvn -B -q -Dmaven.repo.local=/opt/cache/maven -DskipTests -f /opt/starters/servlet/backend/pom.xml package \
    && mvn -B -q -Dmaven.repo.local=/opt/cache/maven -DskipTests -f /opt/starters/boot/backend/pom.xml package \
    && npm --prefix /opt/starters/vue/frontend ci --include=optional --ignore-scripts --no-audit --no-fund --cache=/opt/cache/npm \
    && rm -rf /opt/starters

WORKDIR /opt/course
COPY grader/*.py ./
RUN chmod 0700 /opt/course
ENTRYPOINT ["python", "-B", "/opt/course/rules.py"]
