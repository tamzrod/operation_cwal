package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJobSubmission(t *testing.T) {
	// Create temporary data directory
	tmpDir := t.TempDir()

	q, err := NewQueue(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create queue: %v", err)
	}

	// Submit a valid job
	job := &Job{
		ID:      "test-1",
		Type:    "echo",
		Payload: "hello",
	}

	err = q.SubmitJob(job)
	if err != nil {
		t.Fatalf("Failed to submit job: %v", err)
	}

	// Verify job was stored
	if len(q.jobs) != 1 {
		t.Errorf("Expected 1 job, got %d", len(q.jobs))
	}

	storedJob := q.jobs["test-1"]
	if storedJob == nil {
		t.Fatal("Job not found in queue")
	}

	if storedJob.Status != "pending" {
		t.Errorf("Expected status 'pending', got '%s'", storedJob.Status)
	}
}

func TestJobValidation(t *testing.T) {
	tmpDir := t.TempDir()
	q, _ := NewQueue(tmpDir)

	testCases := []struct {
		name    string
		job     *Job
		wantErr bool
	}{
		{
			name: "valid echo job",
			job: &Job{
				ID:      "test-1",
				Type:    "echo",
				Payload: "hello",
			},
			wantErr: false,
		},
		{
			name: "missing ID",
			job: &Job{
				Type:    "echo",
				Payload: "hello",
			},
			wantErr: true,
		},
		{
			name: "missing type",
			job: &Job{
				ID:      "test-1",
				Payload: "hello",
			},
			wantErr: true,
		},
		{
			name: "invalid type",
			job: &Job{
				ID:      "test-1",
				Type:    "invalid",
				Payload: "hello",
			},
			wantErr: true,
		},
		{
			name: "compute without payload",
			job: &Job{
				ID:   "test-1",
				Type: "compute",
			},
			wantErr: true,
		},
		{
			name: "suspicious content",
			job: &Job{
				ID:      "test-1",
				Type:    "echo",
				Payload: "../etc/passwd",
			},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := q.SubmitJob(tc.job)
			if (err != nil) != tc.wantErr {
				t.Errorf("SubmitJob() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestJobProcessing(t *testing.T) {
	tmpDir := t.TempDir()
	q, _ := NewQueue(tmpDir)

	// Submit jobs
	echoJob := &Job{ID: "echo-1", Type: "echo", Payload: "test"}
	failJob := &Job{ID: "fail-1", Type: "fail", Payload: "test"}

	q.SubmitJob(echoJob)
	q.SubmitJob(failJob)

	// Process echo job (should succeed)
	count, err := q.ProcessNext()
	if err != nil {
		t.Fatalf("ProcessNext() error = %v", err)
	}
	if count != 1 {
		t.Errorf("Expected to process 1 job, got %d", count)
	}

	// Verify echo job completed
	echoJobStored := q.jobs["echo-1"]
	if echoJobStored.Status != "completed" {
		t.Errorf("Expected echo job status 'completed', got '%s'", echoJobStored.Status)
	}

	// Process fail job (should fail)
	count, err = q.ProcessNext()
	if err != nil {
		t.Fatalf("ProcessNext() error = %v", err)
	}
	if count != 1 {
		t.Errorf("Expected to process 1 job, got %d", count)
	}

	// Verify fail job failed
	failJobStored := q.jobs["fail-1"]
	if failJobStored.Status != "failed" {
		t.Errorf("Expected fail job status 'failed', got '%s'", failJobStored.Status)
	}
	if failJobStored.Error == "" {
		t.Error("Expected error message for failed job")
	}
}

func TestQueueStatus(t *testing.T) {
	tmpDir := t.TempDir()
	q, _ := NewQueue(tmpDir)

	// Submit multiple jobs
	q.SubmitJob(&Job{ID: "1", Type: "echo", Payload: "test"})
	q.SubmitJob(&Job{ID: "2", Type: "echo", Payload: "test"})
	q.SubmitJob(&Job{ID: "3", Type: "fail", Payload: "test"})

	// Process some jobs
	q.ProcessNext() // Completes job 1 (echo)
	q.ProcessNext() // Completes job 2 (echo - not fail!)

	status, err := q.GetStatus()
	if err != nil {
		t.Fatalf("GetStatus() error = %v", err)
	}

	if status.TotalJobs != 3 {
		t.Errorf("Expected 3 total jobs, got %d", status.TotalJobs)
	}
	if status.CompletedJobs != 2 {
		t.Errorf("Expected 2 completed jobs, got %d", status.CompletedJobs)
	}
	if status.FailedJobs != 0 {
		t.Errorf("Expected 0 failed jobs, got %d", status.FailedJobs)
	}
	if status.PendingJobs != 1 {
		t.Errorf("Expected 1 pending job, got %d", status.PendingJobs)
	}
}

func TestPersistenceAndRecovery(t *testing.T) {
	tmpDir := t.TempDir()

	// Create queue and add jobs
	q1, _ := NewQueue(tmpDir)
	q1.SubmitJob(&Job{ID: "persist-1", Type: "echo", Payload: "test"})
	q1.SubmitJob(&Job{ID: "persist-2", Type: "compute", Payload: "42"})

	// Process one job
	q1.ProcessNext()

	// Create new queue instance (simulating restart)
	q2, err := NewQueue(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create second queue: %v", err)
	}

	// Recover state
	err = q2.Recover()
	if err != nil {
		t.Fatalf("Recover() error = %v", err)
	}

	// Verify jobs were recovered
	if len(q2.jobs) != 2 {
		t.Errorf("Expected 2 jobs after recovery, got %d", len(q2.jobs))
	}

	// Verify job states
	job1 := q2.jobs["persist-1"]
	if job1 == nil {
		t.Fatal("Job persist-1 not recovered")
	}
	if job1.Status != "completed" {
		t.Errorf("Expected persist-1 status 'completed', got '%s'", job1.Status)
	}

	job2 := q2.jobs["persist-2"]
	if job2 == nil {
		t.Fatal("Job persist-2 not recovered")
	}
	if job2.Status != "pending" {
		t.Errorf("Expected persist-2 status 'pending', got '%s'", job2.Status)
	}
}

func TestReset(t *testing.T) {
	tmpDir := t.TempDir()
	q, _ := NewQueue(tmpDir)

	// Add and process jobs
	q.SubmitJob(&Job{ID: "1", Type: "echo", Payload: "test"})
	q.ProcessNext()

	// Verify jobs exist
	if len(q.jobs) != 1 {
		t.Errorf("Expected 1 job before reset, got %d", len(q.jobs))
	}

	// Reset queue
	err := q.Reset()
	if err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	// Verify queue is empty
	if len(q.jobs) != 0 {
		t.Errorf("Expected 0 jobs after reset, got %d", len(q.jobs))
	}

	// Verify data file was removed
	dataFile := filepath.Join(tmpDir, "jobs.json")
	if _, err := os.Stat(dataFile); !os.IsNotExist(err) {
		t.Error("Data file should not exist after reset")
	}
}

func TestDeterministicBehavior(t *testing.T) {
	tmpDir := t.TempDir()

	// Run same sequence twice
	for i := 0; i < 2; i++ {
		q, _ := NewQueue(tmpDir)
		q.Reset() // Clean start

		// Submit identical jobs
		q.SubmitJob(&Job{ID: "det-1", Type: "echo", Payload: "test"})
		q.SubmitJob(&Job{ID: "det-2", Type: "fail", Payload: "test"})
		q.SubmitJob(&Job{ID: "det-3", Type: "compute", Payload: "100"})

		// Process all jobs
		q.ProcessNext()
		q.ProcessNext()
		q.ProcessNext()

		// Verify deterministic outcomes
		if q.jobs["det-1"].Status != "completed" {
			t.Errorf("Run %d: det-1 should be completed", i+1)
		}
		if q.jobs["det-2"].Status != "failed" {
			t.Errorf("Run %d: det-2 should be failed", i+1)
		}
		if q.jobs["det-3"].Status != "completed" {
			t.Errorf("Run %d: det-3 should be completed", i+1)
		}
	}
}

func TestJobFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	q, _ := NewQueue(tmpDir)

	// Create job file
	jobData := `{
		"id": "file-job-1",
		"type": "echo",
		"payload": "from file"
	}`
	jobFile := filepath.Join(tmpDir, "job.json")
	err := os.WriteFile(jobFile, []byte(jobData), 0644)
	if err != nil {
		t.Fatalf("Failed to write job file: %v", err)
	}

	// Submit from file
	err = q.SubmitJobFromFile(jobFile)
	if err != nil {
		t.Fatalf("SubmitJobFromFile() error = %v", err)
	}

	// Verify job was submitted
	job := q.jobs["file-job-1"]
	if job == nil {
		t.Fatal("Job from file not found in queue")
	}
	if job.Type != "echo" {
		t.Errorf("Expected type 'echo', got '%s'", job.Type)
	}
}

func TestTimestamps(t *testing.T) {
	tmpDir := t.TempDir()
	q, _ := NewQueue(tmpDir)

	job := &Job{ID: "time-1", Type: "echo", Payload: "test"}
	q.SubmitJob(job)

	storedJob := q.jobs["time-1"]
	if storedJob.CreatedAt.IsZero() {
		t.Error("CreatedAt should be set")
	}

	// Process job
	q.ProcessNext()

	processedJob := q.jobs["time-1"]
	if processedJob.StartedAt == nil {
		t.Error("StartedAt should be set after processing")
	}
	if processedJob.EndedAt == nil {
		t.Error("EndedAt should be set after processing")
	}

	// Verify time ordering
	if processedJob.CreatedAt.After(*processedJob.StartedAt) {
		t.Error("CreatedAt should be before StartedAt")
	}
	if processedJob.StartedAt.After(*processedJob.EndedAt) {
		t.Error("StartedAt should be before EndedAt")
	}
}

// Benchmark tests for performance validation
func BenchmarkJobSubmission(b *testing.B) {
	tmpDir := b.TempDir()
	q, _ := NewQueue(tmpDir)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		job := &Job{
			ID:      fmt.Sprintf("bench-%d", i),
			Type:    "echo",
			Payload: "benchmark",
		}
		q.SubmitJob(job)
	}
}

func BenchmarkJobProcessing(b *testing.B) {
	tmpDir := b.TempDir()
	q, _ := NewQueue(tmpDir)

	// Pre-populate with jobs
	for i := 0; i < b.N; i++ {
		job := &Job{
			ID:      fmt.Sprintf("bench-%d", i),
			Type:    "echo",
			Payload: "benchmark",
		}
		q.SubmitJob(job)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q.ProcessNext()
	}
}

// Helper to create test job with specific timestamp
func createTestJob(id, jobType, payload string, createdAt time.Time) *Job {
	return &Job{
		ID:        id,
		Type:      jobType,
		Payload:   payload,
		CreatedAt: createdAt,
	}
}

// Test JSON serialization
func TestJSONSerialization(t *testing.T) {
	job := &Job{
		ID:      "json-test",
		Type:    "echo",
		Payload: "test",
		Status:  "pending",
	}

	data, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("Failed to marshal job: %v", err)
	}

	var decoded Job
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("Failed to unmarshal job: %v", err)
	}

	if decoded.ID != job.ID || decoded.Type != job.Type || decoded.Payload != job.Payload {
		t.Error("JSON round-trip failed")
	}
}