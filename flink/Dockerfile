FROM flink:1.20-java17

# Connector versions must match the Flink minor version (1.20).
ARG MAVEN=https://repo1.maven.org/maven2
RUN cd /opt/flink/lib \
 && curl -fsSLO $MAVEN/org/apache/flink/flink-sql-connector-postgres-cdc/3.6.0-1.20/flink-sql-connector-postgres-cdc-3.6.0-1.20.jar \
 && curl -fsSLO $MAVEN/org/apache/flink/flink-connector-jdbc/3.3.0-1.20/flink-connector-jdbc-3.3.0-1.20.jar \
 && curl -fsSLO $MAVEN/org/postgresql/postgresql/42.7.8/postgresql-42.7.8.jar \
 && mkdir /checkpoints && chown flink:flink /checkpoints /opt/flink/lib/*.jar
