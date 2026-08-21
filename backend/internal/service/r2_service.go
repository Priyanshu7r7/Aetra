package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type R2Service struct {
	client     *s3.Client
	bucketName string
	publicURL  string
}

func NewR2Service(accountID, accessKey, secretKey, bucketName, publicURL string) *R2Service {
	if accountID == "" || accessKey == "" || secretKey == "" {
		log.Println("[R2] Missing credentials, R2 archiving will be disabled.")
		return nil
	}

	r2Resolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...interface{}) (aws.Endpoint, error) {
		return aws.Endpoint{
			URL: fmt.Sprintf("https://%s.r2.cloudflarestorage.com", accountID),
		}, nil
	})

	cfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithEndpointResolverWithOptions(r2Resolver),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		config.WithRegion("auto"),
	)
	
	if err != nil {
		log.Printf("[R2] Failed to initialize R2 config: %v", err)
		return nil
	}

	return &R2Service{
		client:     s3.NewFromConfig(cfg),
		bucketName: bucketName,
		publicURL:  publicURL,
	}
}

// UploadTrack uploads a shipment's track history as a JSON file and returns the generated object key
func (r *R2Service) UploadTrack(blNumber string, track [][]float64) (string, error) {
	if r == nil || r.client == nil {
		return "", fmt.Errorf("R2 service not initialized")
	}

	key := fmt.Sprintf("tracks/%s.json", blNumber)
	
	data, err := json.Marshal(track)
	if err != nil {
		return "", err
	}

	_, err = r.client.PutObject(context.TODO(), &s3.PutObjectInput{
		Bucket:      aws.String(r.bucketName),
		Key:         aws.String(key),
		Body:        bytes.NewReader(data),
		ContentType: aws.String("application/json"),
	})

	if err != nil {
		return "", err
	}

	return key, nil
}

// UploadFile streams any io.Reader to R2 and returns the fully qualified Public URL.
func (r *R2Service) UploadFile(key string, file io.Reader, contentType string) (string, error) {
	if r == nil || r.client == nil {
		// FALLBACK FOR LOCALHOST: Save to local disk if R2 is not configured
		log.Printf("[R2 Bypass] Saving %s to local disk...", key)
		localPath := filepath.Join("uploads", key)
		if err := os.MkdirAll(filepath.Dir(localPath), os.ModePerm); err != nil {
			return "", fmt.Errorf("failed to create local fallback dir: %w", err)
		}
		
		out, err := os.Create(localPath)
		if err != nil {
			return "", fmt.Errorf("failed to create local fallback file: %w", err)
		}
		defer out.Close()
		
		if _, err := io.Copy(out, file); err != nil {
			return "", fmt.Errorf("failed to write local fallback file: %w", err)
		}
		
		// Return the local URL path for development
		return "/" + localPath, nil
	}

	_, err := r.client.PutObject(context.TODO(), &s3.PutObjectInput{
		Bucket:      aws.String(r.bucketName),
		Key:         aws.String(key),
		Body:        file,
		ContentType: aws.String(contentType),
	})

	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s/%s", r.publicURL, key), nil
}
