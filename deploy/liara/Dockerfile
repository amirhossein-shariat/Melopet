# Melopet server for Liara (or any Docker host). Nothing is compiled here: the binary next to
# this file is already built, so the deploy does not depend on downloading Go or its modules.
FROM alpine:3.20
WORKDIR /app
COPY melopet-server /app/melopet-server
RUN chmod +x /app/melopet-server
EXPOSE 8090
# all data (database, uploads, backups) lives in /app/pb_data — mount a disk there
CMD ["/app/melopet-server", "serve", "--http=0.0.0.0:8090", "--dir=/app/pb_data"]
