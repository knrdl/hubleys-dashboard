package health

import (
	"net/http"
	"os"

	"golang.org/x/sys/unix"

	"hubleys/internal/response"
)

const minFreeBytes = 25 * 1024 * 1024 // 25 MiB

// Handler returns an http.HandlerFunc that checks:
//   - logosDir exists and is a directory
//   - usersDir exists and is writable
//   - usersDir has at least 25 MiB of free space
func Handler(logosDir, usersDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isDir(logosDir) {
			response.Error(w, http.StatusInternalServerError, "logos directory does not exist")
			return
		}
		if !canWrite(usersDir) {
			response.Error(w, http.StatusInternalServerError, "users data directory is not writable")
			return
		}
		if space, err := availableSpace(usersDir); err != nil || space < minFreeBytes {
			response.Error(w, http.StatusInternalServerError, "less than 25 MiB storage available for user data")
			return
		}
		response.JSON(w, http.StatusOK, "ok")
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func canWrite(path string) bool {
	return unix.Access(path, unix.R_OK|unix.W_OK) == nil
}

func availableSpace(path string) (uint64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return 0, err
	}
	return stat.Bavail * uint64(stat.Bsize), nil
}
