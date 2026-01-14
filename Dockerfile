FROM golang:1.24.4-alpine

RUN apk add --no-cache git ffmpeg python3 curl ca-certificates

RUN curl -L https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp -o /usr/local/bin/yt-dlp && \
    chmod a+rx /usr/local/bin/yt-dlp

WORKDIR /app

COPY . .

RUN go mod download

RUN CGO_ENABLED=0 go build -o transcription-app ./cmd/bot

CMD ["./transcription-app"]
