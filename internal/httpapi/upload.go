package httpapi

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"zelior/internal/system"
)

const uploadMemoryLimit = 1 << 20

var (
	errUploadCount = errors.New("expected one file")
	errUploadEmpty = errors.New("empty upload")
)

type uploadFile struct {
	io.ReadSeeker
	name string
	size int64
	temp *os.File
}

func (f *uploadFile) close() {
	if f.temp == nil {
		return
	}
	name := f.temp.Name()
	_ = f.temp.Close()
	if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
		slog.Warn("could not remove temporary upload")
	}
}

// Keep the original system temp location when writable. Some service accounts
// can only write under the configured attachment root. Never change process-wide
// temp settings or derive a temporary filename from client input.
func uploadTemp(root string) (*os.File, error) {
	file, err := os.CreateTemp("", "zelior-upload-*")
	if err == nil || root == "" {
		return file, err
	}
	dir := filepath.Join(root, ".tmp")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return os.CreateTemp(dir, "upload-*")
}

func (f *uploadFile) read(part io.Reader, root string) error {
	var buf bytes.Buffer
	n, err := io.Copy(&buf, io.LimitReader(part, uploadMemoryLimit+1))
	if err != nil {
		return err
	}
	if n == 0 {
		return errUploadEmpty
	}
	if n <= uploadMemoryLimit {
		f.ReadSeeker = bytes.NewReader(buf.Bytes())
		f.size = n
		return nil
	}
	f.temp, err = uploadTemp(root)
	if err != nil {
		return err
	}
	// Use the same open handle for writing and reading. Never reopen by name.
	total := io.MultiReader(&buf, part)
	f.size, err = io.Copy(f.temp, io.LimitReader(total, system.MaxAttachmentSize+1))
	if err != nil {
		return err
	}
	if f.size > system.MaxAttachmentSize {
		return &http.MaxBytesError{Limit: system.MaxAttachmentSize}
	}
	f.ReadSeeker = f.temp
	_, err = f.Seek(0, io.SeekStart)
	return err
}

func readUpload(req *http.Request, root string) (file *uploadFile, err error) {
	reader, err := req.MultipartReader()
	if err != nil {
		return nil, err
	}
	var upload uploadFile
	defer func() {
		if err != nil {
			upload.close()
		}
	}()
	for count := 0; ; count++ {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if count >= 1000 {
			return nil, multipart.ErrMessageTooLarge
		}
		if part.FileName() == "" {
			continue
		}
		if part.FormName() != "file" || upload.ReadSeeker != nil {
			return nil, errUploadCount
		}
		upload.name = part.FileName()
		if err := upload.read(part, root); err != nil {
			return nil, err
		}
	}
	if upload.ReadSeeker == nil {
		return nil, errUploadCount
	}
	return &upload, nil
}

func uploadReadError(c *gin.Context, err error) {
	var tooLarge *http.MaxBytesError
	var disk *os.PathError
	switch {
	case errors.As(err, &tooLarge):
		writeError(c, 413, "REQUEST_TOO_LARGE", "单个文件不能超过 128 MB")
	case errors.Is(err, errUploadCount):
		writeError(c, 400, "UPLOAD_FILE_REQUIRED", "每次请求需要上传一个文件")
	case errors.Is(err, errUploadEmpty):
		writeError(c, 400, "UPLOAD_EMPTY", "文件内容为空，请重新选择文件")
	case errors.As(err, &disk):
		slog.Warn("attachment temporary storage failed", "operation", disk.Op, "cause", disk.Err.Error())
		writeError(c, 503, "UPLOAD_TEMPORARY_STORAGE", "服务器无法暂存附件，请检查临时目录的写入权限和可用空间")
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		writeError(c, 400, "UPLOAD_INTERRUPTED", "文件传输中断，请重新选择文件后重试")
	default:
		writeError(c, 400, "UPLOAD_FORMAT", "无法读取上传内容，请重新选择文件后重试")
	}
}
