package clients

import (
	"context"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"vyshbuild/gateway/internal/app"
	"vyshbuild/gateway/internal/projection"
)

// StoreClient — адаптер app.SubmissionStore к storing-service.
type StoreClient struct{ base }

func NewStore(baseURL string, timeout time.Duration) *StoreClient {
	return &StoreClient{base{service: "storing", baseURL: baseURL, http: &http.Client{Timeout: timeout}}}
}

// Save формирует тело POST /files потоком через io.Pipe. Файл читает из
// уже разобранной формы, которую HTTP-обработчик передаёт приложению.
func (c *StoreClient) Save(ctx context.Context, s app.NewSubmission) (projection.Submission, error) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		pw.CloseWithError(writeSubmissionForm(mw, s))
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/files", pr)
	if err != nil {
		pr.Close()
		return projection.Submission{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := c.do(req)
	if err != nil {
		return projection.Submission{}, err
	}
	defer resp.Body.Close()
	var out storeSubmission
	if err := c.decode(resp, &out); err != nil {
		return projection.Submission{}, err
	}
	return out.toProjection(), nil
}

func writeSubmissionForm(mw *multipart.Writer, s app.NewSubmission) error {
	if err := mw.WriteField("student", s.Student); err != nil {
		return err
	}
	if err := mw.WriteField("assignment_id", s.AssignmentID); err != nil {
		return err
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, quoteEscaper.Replace(s.Filename)))
	ct := s.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	h.Set("Content-Type", ct)
	part, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, s.Content); err != nil {
		return err
	}
	return mw.Close()
}

var quoteEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "")

func (c *StoreClient) Get(ctx context.Context, id string) (projection.Submission, error) {
	var out storeSubmission
	if err := c.getJSON(ctx, "/submissions/"+url.PathEscape(id), &out); err != nil {
		return projection.Submission{}, err
	}
	return out.toProjection(), nil
}

func (c *StoreClient) ListByAssignment(ctx context.Context, assignmentID string) ([]projection.Submission, error) {
	var out storeSubmissionList
	if err := c.getJSON(ctx, "/submissions?assignment_id="+url.QueryEscape(assignmentID), &out); err != nil {
		return nil, err
	}
	subs := make([]projection.Submission, 0, len(out.Items))
	for _, s := range out.Items {
		subs = append(subs, s.toProjection())
	}
	return subs, nil
}

// OpenFile отдаёт поток байтов артефакта; закрыть Content обязан вызывающий.
func (c *StoreClient) OpenFile(ctx context.Context, fileID string) (app.File, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/files/"+url.PathEscape(fileID), nil)
	if err != nil {
		return app.File{}, err
	}
	resp, err := c.do(req)
	if err != nil {
		return app.File{}, err
	}
	f := app.File{ContentType: resp.Header.Get("Content-Type"), Content: resp.Body}
	f.Size, _ = strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil {
		f.Filename = params["filename"]
	}
	return f, nil
}
