package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Job represents a single unit of work
type Job struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Payload   string    `json:"payload"`
	Status    string    `json:"status"` // pending, processing, completed, failed
	CreatedAt time.Time `json:"created_at"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
	Error     string    `json:"error,omitempty"`
}

// QueueStatus represents the current state of the queue
type QueueStatus struct {
	TotalJobs     int `json:"total_jobs"`
	PendingJobs   int `json:"pending_jobs"`
	CompletedJobs int `json:"completed_jobs"`
	FailedJobs    int `json:"failed_jobs"`
}

// Queue manages job storage and processing
type Queue struct {
	dataDir string
	jobs    map[string]*Job
	order   []string // Maintain insertion order
}

// NewQueue creates a new queue with the specified data directory
func NewQueue(dataDir string) (*Queue, error) {
	// Create data directory if it doesn't exist
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	q := &Queue{
		dataDir: dataDir,
		jobs:    make(map[string]*Job),
		order:   []string{},
	}

	return q, nil
}

// SubmitJobFromFile submits a job from a JSON file
func (q *Queue) SubmitJobFromFile(filename string) error {
	if filename == "" {
		return fmt.Errorf("job file required")
	}

	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read job file: %w", err)
	}

	var job Job
	if err := json.Unmarshal(data, &job); err != nil {
		return fmt.Errorf("failed to parse job JSON: %w", err)
	}

	return q.SubmitJob(&job)
}

// SubmitJob submits a job to the queue
func (q *Queue) SubmitJob(job *Job) error {
	// Validate job
	if err := validateJob(job); err != nil {
		return fmt.Errorf("invalid job: %w", err)
	}

	// Set initial status and timestamp
	job.Status = "pending"
	job.CreatedAt = time.Now()

	// Store job
	q.jobs[job.ID] = job
	q.order = append(q.order, job.ID)

	// Persist to disk
	return q.persist()
}

// ProcessNext processes the next pending job
func (q *Queue) ProcessNext() (int, error) {
	// Find next pending job
	var nextJob *Job
	for _, id := range q.order {
		job := q.jobs[id]
		if job.Status == "pending" {
			nextJob = job
			break
		}
	}

	if nextJob == nil {
		return 0, nil // No jobs to process
	}

	// Mark as processing
	now := time.Now()
	nextJob.Status = "processing"
	nextJob.StartedAt = &now

	// Simulate work (deterministic based on payload)
	err := q.simulateWork(nextJob)

	// Update status based on result
	endTime := time.Now()
	nextJob.EndedAt = &endTime

	if err != nil {
		nextJob.Status = "failed"
		nextJob.Error = err.Error()
	} else {
		nextJob.Status = "completed"
	}

	// Persist changes
	if err := q.persist(); err != nil {
		return 0, fmt.Errorf("failed to persist after processing: %w", err)
	}

	return 1, nil
}

// simulateWork performs deterministic simulated work on a job
func (q *Queue) simulateWork(job *Job) error {
	// Simulate work based on job type
	switch job.Type {
	case "echo":
		// Echo jobs always succeed
		return nil
	case "fail":
		// Fail jobs always fail
		return fmt.Errorf("simulated failure for job %s", job.ID)
	case "compute":
		// Compute jobs succeed if payload is valid number
		if job.Payload == "" {
			return fmt.Errorf("compute job requires numeric payload")
		}
		// Simple validation - in real implementation would do actual computation
		return nil
	default:
		return fmt.Errorf("unknown job type: %s", job.Type)
	}
}

// GetStatus returns the current queue status
func (q *Queue) GetStatus() (*QueueStatus, error) {
	status := &QueueStatus{
		TotalJobs: len(q.jobs),
	}

	for _, job := range q.jobs {
		switch job.Status {
		case "pending":
			status.PendingJobs++
		case "completed":
			status.CompletedJobs++
		case "failed":
			status.FailedJobs++
		}
	}

	return status, nil
}

// Reset clears all jobs and resets the queue
func (q *Queue) Reset() error {
	q.jobs = make(map[string]*Job)
	q.order = []string{}

	// Remove data file
	dataFile := q.dataFilePath()
	if err := os.Remove(dataFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove data file: %w", err)
	}

	return nil
}

// Recover attempts to recover queue state from disk
func (q *Queue) Recover() error {
	dataFile := q.dataFilePath()

	// Check if data file exists
	if _, err := os.Stat(dataFile); os.IsNotExist(err) {
		// No data to recover - this is fine
		return nil
	}

	// Read data file
	data, err := os.ReadFile(dataFile)
	if err != nil {
		return fmt.Errorf("failed to read data file: %w", err)
	}

	// Parse jobs
	var jobs map[string]*Job
	if err := json.Unmarshal(data, &jobs); err != nil {
		return fmt.Errorf("failed to parse data file: %w", err)
	}

	// Restore jobs and order
	q.jobs = jobs
	q.order = []string{}

	// Reconstruct order from timestamps
	type jobWithID struct {
		id  string
		job *Job
	}
	var jobsWithTime []jobWithID

	for id, job := range q.jobs {
		jobsWithTime = append(jobsWithTime, jobWithID{id, job})
	}

	// Sort by creation time
	for i := 0; i < len(jobsWithTime); i++ {
		for j := i + 1; j < len(jobsWithTime); j++ {
			if jobsWithTime[j].job.CreatedAt.Before(jobsWithTime[i].job.CreatedAt) {
				jobsWithTime[i], jobsWithTime[j] = jobsWithTime[j], jobsWithTime[i]
			}
		}
	}

	for _, jwt := range jobsWithTime {
		q.order = append(q.order, jwt.id)
	}

	return nil
}

// persist saves the current queue state to disk
func (q *Queue) persist() error {
	data, err := json.MarshalIndent(q.jobs, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal jobs: %w", err)
	}

	dataFile := q.dataFilePath()
	if err := os.WriteFile(dataFile, data, 0644); err != nil {
		return fmt.Errorf("failed to write data file: %w", err)
	}

	return nil
}

// dataFilePath returns the path to the data persistence file
func (q *Queue) dataFilePath() string {
	return filepath.Join(q.dataDir, "jobs.json")
}