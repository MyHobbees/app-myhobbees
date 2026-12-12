package mail

import (
	"bytes"
	htmltemplate "html/template"
	texttemplate "text/template"
)

const (
	colorGreen  = "#4e6e58"
	colorYellow = "#f9c74f"
	colorCream  = "#fff7e5"
)

type line struct {
	Label string
	Value string
}

type content struct {
	Subject    string
	Preheader  string
	Title      string
	Greeting   string
	Paragraphs []string
	Lines      []line
	Address    []string
	CTALabel   string
	CTAURL     string
	Closing    []string
}

type view struct {
	content
	Green, Yellow, Cream string
}

var htmlLayout = htmltemplate.Must(htmltemplate.New("layout").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Subject}}</title></head>
<body style="margin:0;padding:0;background:{{.Cream}};font-family:Nunito,Helvetica,Arial,sans-serif;color:#2d2d2d;">
<span style="display:none;max-height:0;overflow:hidden;opacity:0;">{{.Preheader}}</span>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:{{.Cream}};padding:24px 12px;"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background:#ffffff;border-radius:16px;overflow:hidden;">
<tr><td style="background:{{.Green}};padding:20px 28px;color:#ffffff;font-size:22px;font-weight:700;">MyHobbees <span style="color:{{.Yellow}};">&#9679;</span></td></tr>
<tr><td style="padding:28px;">
<h1 style="margin:0 0 16px;font-size:22px;color:{{.Green}};">{{.Title}}</h1>
<p style="margin:0 0 16px;font-size:16px;line-height:1.5;">{{.Greeting}}</p>
{{range .Paragraphs}}<p style="margin:0 0 16px;font-size:16px;line-height:1.5;">{{.}}</p>{{end}}
{{if .Lines}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 16px;background:{{.Cream}};border-radius:12px;padding:8px 16px;">
{{range .Lines}}<tr><td style="padding:6px 0;font-size:15px;">{{.Label}}</td><td align="right" style="padding:6px 0;font-size:15px;font-weight:700;">{{.Value}}</td></tr>{{end}}
</table>{{end}}
{{if .Address}}<p style="margin:0 0 16px;font-size:15px;line-height:1.5;"><strong>Adresse de livraison</strong><br>{{range $i, $l := .Address}}{{if $i}}<br>{{end}}{{$l}}{{end}}</p>{{end}}
{{if .CTAURL}}<p style="margin:24px 0;text-align:center;"><a href="{{.CTAURL}}" style="display:inline-block;background:{{.Yellow}};color:#2d2d2d;font-weight:700;text-decoration:none;padding:14px 28px;border-radius:999px;">{{.CTALabel}}</a></p>
<p style="margin:0 0 16px;font-size:13px;line-height:1.5;color:#6b6b6b;">Si le bouton ne fonctionne pas, copie ce lien dans ton navigateur :<br><a href="{{.CTAURL}}" style="color:{{.Green}};word-break:break-all;">{{.CTAURL}}</a></p>{{end}}
{{range .Closing}}<p style="margin:0 0 16px;font-size:16px;line-height:1.5;">{{.}}</p>{{end}}
</td></tr>
<tr><td style="background:{{.Cream}};padding:16px 28px;font-size:12px;color:#6b6b6b;">MyHobbees, des box créatives à faire chez toi. Tu as une question ? Réponds simplement à cet email.</td></tr>
</table></td></tr></table></body></html>`))

var textLayout = texttemplate.Must(texttemplate.New("text").Parse(`{{.Title}}

{{.Greeting}}
{{range .Paragraphs}}
{{.}}
{{end}}{{if .Lines}}
{{range .Lines}}- {{.Label}} : {{.Value}}
{{end}}{{end}}{{if .Address}}
Adresse de livraison :
{{range .Address}}{{.}}
{{end}}{{end}}{{if .CTAURL}}
{{.CTALabel}} : {{.CTAURL}}
{{end}}{{range .Closing}}
{{.}}
{{end}}
--
MyHobbees, des box créatives à faire chez toi.
`))

func render(c content) (string, string, error) {
	v := view{content: c, Green: colorGreen, Yellow: colorYellow, Cream: colorCream}
	var h, t bytes.Buffer
	if err := htmlLayout.Execute(&h, v); err != nil {
		return "", "", err
	}
	if err := textLayout.Execute(&t, v); err != nil {
		return "", "", err
	}
	return h.String(), t.String(), nil
}
