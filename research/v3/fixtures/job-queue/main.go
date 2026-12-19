package main

import (
	"flag"
	"fmt"
	"os"
)

const version = "1.0.0"

func main() {
	var (
		dataDir = flag.String("data", "./data", "Directory for job data persistence")
		command = flag.String("cmd", "", "Command: submit, process, status, reset")
		jobFile = flag.String("job", "", "Job specification file (for submit)")
		showVer = flag.Bool("version", false, "Show version")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("job-queue fixture v%s\n", version)
		os.Exit(0)
	}

	if *command == "" {
		fmt.Fprintln(os.Stderr, "Error: -cmd required")
		flag.Usage()
		os.Exit(1)
	}

	q, err := NewQueue(*dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing queue: %v\n", err)
		os.Exit(1)
	}

	// Attempt recovery on startup
	if err := q.Recover(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: recovery failed: %v\n", err)
		// Continue anyway - fresh start is acceptable
	}

	switch *command {
	case "submit":
		err := q.SubmitJobFromFile(*jobFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error submitting job: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Job submitted successfully")

	case "process":
		count, err := q.ProcessNext()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error processing job: %v\n", err)
			os.Exit(1)
		}
		if count == 0 {
			fmt.Println("No jobs to process")
		} else {
			fmt.Printf("Processed %d job(s)\n", count)
		}

	case "status":
		status, err := q.GetStatus()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting status: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Queue status:\n")
		fmt.Printf("  Total jobs: %d\n", status.TotalJobs)
		fmt.Printf("  Pending: %d\n", status.PendingJobs)
		fmt.Printf("  Completed: %d\n", status.CompletedJobs)
		fmt.Printf("  Failed: %d\n", status.FailedJobs)

	case "reset":
		err := q.Reset()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error resetting queue: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Queue reset successfully")

	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", *command)
		flag.Usage()
		os.Exit(1)
	}
}