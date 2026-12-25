package domain

import "time"

type Server struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	FolderName  string    `json:"folderName"`
	Version     string    `json:"version"`
	Loader      string    `json:"loader"`
	Port        int       `json:"port"`
	RAM         int       `json:"ram"`
	Status      string    `json:"status"`
	CustomArgs  string    `json:"customArgs"`
	JavaVersion int       `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
}

type ProgressEvent struct {
	ServerID     string  `json:"serverId"`
	Message      string  `json:"message"`
	Progress     float64 `json:"progress"`
	CurrentBytes int64   `json:"currentBytes"`
	TotalBytes   int64   `json:"totalBytes"`
}
