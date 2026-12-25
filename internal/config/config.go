package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
)

// Options содержит параметры конфигурации приложения.
type Options struct {
	AppENV              string
	HTTPAddr            string
	DatabaseDSN         string
	MaxUploadByteSize   int64
	S3Endpoint          string
	S3Bucket            string
	S3Region            string
	S3AccessKeyID       string
	S3SecretAccessKey   string
	RabbitURL           string
	OTLPLogsEndpoint    string
	OTLPMetricsEndpoint string
	OTLPTracesEndpoint  string
}

// NewConfig загружает конфигурацию из ENV и флагов.
// Приоритет: флаги > ENV > значения по умолчанию.
func NewConfig(args []string) (*Options, error) {
	opts := &Options{
		AppENV:              "development",
		HTTPAddr:            "localhost:8080",
		OTLPLogsEndpoint:    "localhost:4317",
		OTLPTracesEndpoint:  "localhost:4317",
		OTLPMetricsEndpoint: "localhost:4318",
	}

	if err := loadFromEnv(opts); err != nil {
		return nil, fmt.Errorf("error by load from env: %w", err)
	}
	if err := parseFlags(opts, args); err != nil {
		return nil, fmt.Errorf("error by parse flags: %w", err)
	}

	if err := opts.validate(); err != nil {
		return nil, fmt.Errorf("error by validate config options: %w", err)
	}

	return opts, nil
}

func loadFromEnv(opts *Options) error {
	if v, ok := os.LookupEnv("APP_ENV"); ok {
		opts.AppENV = v
	}
	if v, ok := os.LookupEnv("HTTP_ADDR"); ok {
		opts.HTTPAddr = v
	}
	if v, ok := os.LookupEnv("DATABASE_DSN"); ok {
		opts.DatabaseDSN = v
	}
	if v, ok := os.LookupEnv("MAX_UPLOAD_BYTE_SIZE"); ok {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid MAX_UPLOAD_BYTE_SIZE: %w", err)
		}
		opts.MaxUploadByteSize = n
	}
	if v, ok := os.LookupEnv("S3_ENDPOINT"); ok {
		opts.S3Endpoint = v
	}
	if v, ok := os.LookupEnv("S3_BUCKET"); ok {
		opts.S3Bucket = v
	}
	if v, ok := os.LookupEnv("S3_REGION"); ok {
		opts.S3Region = v
	}
	if v, ok := os.LookupEnv("S3_ACCESS_KEY_ID"); ok {
		opts.S3AccessKeyID = v
	}
	if v, ok := os.LookupEnv("S3_SECRET_ACCESS_KEY"); ok {
		opts.S3SecretAccessKey = v
	}
	if v, ok := os.LookupEnv("RABBIT_URL"); ok {
		opts.RabbitURL = v
	}
	if v, ok := os.LookupEnv("OTLP_LOGS_ENDPOINT"); ok {
		opts.OTLPLogsEndpoint = v
	}
	if v, ok := os.LookupEnv("OTLP_METRICS_ENDPOINT"); ok {
		opts.OTLPMetricsEndpoint = v
	}
	if v, ok := os.LookupEnv("OTLP_TRACES_ENDPOINT"); ok {
		opts.OTLPTracesEndpoint = v
	}

	return nil
}

func parseFlags(opts *Options, args []string) error {
	fs := flag.NewFlagSet("gophprofile", flag.ContinueOnError)
	fs.StringVar(&opts.HTTPAddr, "a", opts.HTTPAddr, "HTTP server address")
	fs.StringVar(&opts.DatabaseDSN, "d", opts.DatabaseDSN, "Postgres DSN")
	return fs.Parse(args)
}

func (opts *Options) validate() error {
	if opts.DatabaseDSN == "" {
		return errors.New("database DSN is required (env DATABASE_DSN or flag -d)")
	}
	if opts.S3Endpoint == "" {
		return errors.New("s3 endpoint is required")
	}
	if opts.S3Bucket == "" {
		return errors.New("s3 bucket is required")
	}
	if opts.S3AccessKeyID == "" {
		return errors.New("s3 access key is required")
	}
	if opts.S3SecretAccessKey == "" {
		return errors.New("s3 secret key is required")
	}
	if opts.RabbitURL == "" {
		return errors.New("rabbit URL is required")
	}

	if _, port, err := net.SplitHostPort(opts.OTLPLogsEndpoint); err != nil {
		return fmt.Errorf("incorrect host: %w", err)
	} else if _, err := strconv.Atoi(port); err != nil {
		return fmt.Errorf("incorrect port: %w", err)
	}

	if _, port, err := net.SplitHostPort(opts.OTLPMetricsEndpoint); err != nil {
		return fmt.Errorf("incorrect host: %w", err)
	} else if _, err := strconv.Atoi(port); err != nil {
		return fmt.Errorf("incorrect port: %w", err)
	}

	if _, port, err := net.SplitHostPort(opts.OTLPTracesEndpoint); err != nil {
		return fmt.Errorf("incorrect host: %w", err)
	} else if _, err := strconv.Atoi(port); err != nil {
		return fmt.Errorf("incorrect port: %w", err)
	}

	return nil
}
