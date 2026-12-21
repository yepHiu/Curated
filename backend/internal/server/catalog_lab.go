//go:build metadata_lab && no_scraper && !release

package server

import (
	_ "embed"
	"encoding/base64"
	"html/template"
	"net/http"
	"os"
	"strconv"
	"strings"

	"curated-backend/internal/catalog"
)

//go:embed catalog_lab.html
var labSource string

//go:embed catalog_lab.js
var labJS []byte

var labView = template.Must(template.New("catalog").Parse(labSource))

const labPath = "/api/metadata-lab"

type labOption struct {
	ID, Name     string
	Ready, Probe bool
}

// labPage 不包含服务地址、访问凭据或上游响应对象。
type labPage struct {
	Options                                         []labOption
	Selected, Name, Kind, Keyword, ParentID, Action string
	HasEpisodes                                     bool
	Hits                                            []catalog.Item
	Item                                            *catalog.Item
	Poster                                          template.URL
	Error, Message                                  string
}

// registerCatalogLab 复用 Server 的 PIN 与直连本机校验，未设置专用目录时不开放入口。
func registerCatalogLab(mux *http.ServeMux) {
	dir := os.Getenv("CURATED_CATALOG_DIR")
	if dir == "" {
		return
	}
	// 每个请求重读本机启用的连接，停用后不再接受旧表单的来源。
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'self'; base-uri 'none'")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var page labPage
		if r.Method == http.MethodPost {
			if r.Header.Get("Origin") != requestOrigin(r) {
				http.Error(w, "origin rejected", 403)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 8192)
			if r.ParseForm() != nil {
				http.Error(w, "invalid form", 400)
				return
			}
			page.Selected = r.PostForm.Get("service")
			page.Keyword = r.PostForm.Get("keyword")
			page.Action = r.PostForm.Get("action")
		}
		services, err := catalog.Load(dir)
		if err != nil {
			page.Error = "无法读取本机连接配置，请检查目录和描述文件。"
		}
		var current *catalog.Service
		for _, s := range services {
			page.Options = append(page.Options, labOption{s.Binding.ID, s.Binding.Name, s.Ready(), s.Profile.Probe != ""})
			if page.Selected == s.Binding.ID || r.Method == http.MethodGet && current == nil {
				current = s
			}
		}
		if current != nil {
			page.Selected = current.Binding.ID
			page.Name = current.Binding.Name
			page.Kind = current.Profile.Kind
			page.HasEpisodes = current.Profile.Episode != nil

			if r.Method == http.MethodPost {
				if e := page.preview(r, current); e != nil {
					page.Error = labError(e)
				}
			}
		} else if page.Error == "" {
			page.Error = "尚未启用该来源，请检查本机连接配置。"
		}
		if err := labView.Execute(w, page); err != nil {
			return
		}
	}
	// 等待提示脚本与测试页遵守相同访问边界。
	serveJS := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(labJS)
	}
	mux.HandleFunc("GET "+labPath+"/ui.js", localServerManagement(serveJS))
	for _, method := range []string{"GET", "POST"} {
		mux.HandleFunc(method+" "+labPath, localServerManagement(handler))
	}
}

// preview 每次只执行手动选择的动作，候选需用户确认，再按来源内 ID 取详情。
func (p *labPage) preview(r *http.Request, s *catalog.Service) error {
	ctx := r.Context()
	id := r.PostForm.Get("id")
	if !s.Ready() {
		return catalog.ErrToken
	}
	switch p.Action {
	case "probe":
		if err := s.Probe(ctx); err != nil {
			return err
		}
		p.Message = "服务检查通过。具体条目和图片需分别验证。"
	case "search":
		hits, err := s.Search(ctx, p.Keyword)
		if err != nil {
			return err
		}
		p.Hits = hits
		if len(hits) == 0 {
			p.Message = "没有匹配的候选，请调整搜索词。"
		}
	case "details":
		v, err := s.Details(ctx, id)
		if err != nil {
			return err
		}
		p.Item = &v
		p.ParentID = id
		data, err := s.Poster(ctx, v)
		if err == nil {
			// 客户端只接收校验过的位图，外部地址不参与模板拼接。
			typ := http.DetectContentType(data)
			if typ == "image/jpeg" || typ == "image/png" || typ == "image/webp" {
				p.Poster = template.URL("data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(data))
			}
		} else if err != catalog.ErrUnsupported {
			p.Message = "详情已获取。海报加载失败，已保留文字资料。"
		}
	case "episode":
		p.ParentID = id
		season := 0
		var err error
		if p.Kind == "tv" {
			season, err = strconv.Atoi(r.PostForm.Get("season"))
			if err != nil {
				return catalog.ErrInput
			}
		}
		episode, err := strconv.Atoi(r.PostForm.Get("episode"))
		if err != nil {
			return catalog.ErrInput
		}
		item, err := s.Episode(ctx, id, season, episode)
		if err != nil {
			return err
		}
		p.Item = &item
	default:
		return catalog.ErrInput
	}
	return nil
}

// labError 用稳定分类说明问题，避免输出第三方正文或错误中的原始 URL。
func labError(err error) string {
	messages := map[error]string{
		catalog.ErrInput:       "请输入片名、编号或有效的季集序号，不能使用 URL 或文件路径。",
		catalog.ErrAuth:        "服务拒绝了请求，请检查访问凭据和授权。",
		catalog.ErrToken:       "本机尚未配置此连接的读取令牌。",
		catalog.ErrLimit:       "服务限制了访问频率，请稍后重试。",
		catalog.ErrNotFound:    "服务没有返回匹配记录，请检查来源和条目标识。",
		catalog.ErrMismatch:    "来源、记录或季集标识不一致，已停止匹配。",
		catalog.ErrUnsupported: "当前来源未配置该能力。",
		catalog.ErrResponse:    "服务响应不符合描述文件。",
		catalog.ErrOffline:     "服务暂时不可用或请求超时。",
	}
	if msg := messages[err]; msg != "" {
		return msg + " · " + strings.ToUpper(err.Error())
	}
	return "请检查服务配置。"
}
