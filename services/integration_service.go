package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"go-microservice/metrics"
)

type AuditEvent struct {
	Action    string    `json:"action"`
	UserID    int       `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

type AuditObject struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"last_modified"`
}

type IntegrationService struct {
	client        *minio.Client
	bucket        string
	audits        chan AuditEvent
	notifications chan AuditEvent
	errors        chan error
	sequence      atomic.Uint64
}

func NewIntegrationService(ctx context.Context, endpoint, accessKey, secretKey, bucket string, useSSL bool) (*IntegrationService, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		exists, err := client.BucketExists(ctx, bucket)
		if err == nil {
			if !exists {
				if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
					return nil, fmt.Errorf("create bucket: %w", err)
				}
			}
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("connect to MinIO: %w", err)
		case <-time.After(time.Second):
		}
	}

	return &IntegrationService{
		client:        client,
		bucket:        bucket,
		audits:        make(chan AuditEvent, 1024),
		notifications: make(chan AuditEvent, 1024),
		errors:        make(chan error, 128),
	}, nil
}

func (s *IntegrationService) Start() {
	go s.processAudits()
	go s.processNotifications()
	go s.processErrors()
}

func (s *IntegrationService) Audit(action string, userID int) {
	event := AuditEvent{Action: action, UserID: userID, CreatedAt: time.Now().UTC()}
	select {
	case s.audits <- event:
	default:
		s.reportError(fmt.Errorf("audit queue is full"))
	}
}

func (s *IntegrationService) Notify(action string, userID int) {
	event := AuditEvent{Action: action, UserID: userID, CreatedAt: time.Now().UTC()}
	select {
	case s.notifications <- event:
	default:
		s.reportError(fmt.Errorf("notification queue is full"))
	}
}

func (s *IntegrationService) ListAudit(ctx context.Context) ([]AuditObject, error) {
	objects := make([]AuditObject, 0)
	for object := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Recursive: true}) {
		if object.Err != nil {
			return nil, object.Err
		}
		objects = append(objects, AuditObject{
			Key:          object.Key,
			Size:         object.Size,
			LastModified: object.LastModified,
		})
		if len(objects) == 100 {
			break
		}
	}
	return objects, nil
}

func (s *IntegrationService) processAudits() {
	for event := range s.audits {
		data, err := json.Marshal(event)
		if err != nil {
			s.reportError(err)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		key := fmt.Sprintf("audit/%d-%d-%d.json", event.CreatedAt.UnixNano(), event.UserID, s.sequence.Add(1))
		_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: "application/json"})
		cancel()
		if err != nil {
			s.reportError(fmt.Errorf("save audit event: %w", err))
		}
	}
}

func (s *IntegrationService) processNotifications() {
	for event := range s.notifications {
		log.Printf("notification sent: action=%s user_id=%d", event.Action, event.UserID)
	}
}

func (s *IntegrationService) processErrors() {
	for err := range s.errors {
		metrics.AsyncErrors.Inc()
		log.Printf("asynchronous error: %v", err)
	}
}

func (s *IntegrationService) reportError(err error) {
	select {
	case s.errors <- err:
	default:
		log.Printf("asynchronous error: %v", err)
	}
}
