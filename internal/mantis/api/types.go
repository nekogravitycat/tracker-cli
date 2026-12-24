package mantis

// Ref is the {id, name} shape Mantis uses for users, projects, statuses and
// other enumerations. Label is the localized display text of an enumeration.
type Ref struct {
	ID    int    `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Label string `json:"label,omitempty"`
}

// Attachment describes a file on an issue or a note. Content is base64 and is
// only returned by the files endpoints.
type Attachment struct {
	ID          int    `json:"id"`
	Reporter    *Ref   `json:"reporter,omitempty"`
	CreatedAt   string `json:"created_at,omitempty"`
	Filename    string `json:"filename"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type,omitempty"`
	Content     string `json:"content,omitempty"`
}

// Note is a comment on an issue.
type Note struct {
	ID          int          `json:"id"`
	Reporter    *Ref         `json:"reporter,omitempty"`
	Text        string       `json:"text"`
	ViewState   *Ref         `json:"view_state,omitempty"`
	CreatedAt   string       `json:"created_at,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// Issue is the subset of a Mantis issue this tool shows. The change history is
// deliberately left out: it is long and rarely useful to a reader.
type Issue struct {
	ID                    int          `json:"id"`
	Summary               string       `json:"summary,omitempty"`
	Description           string       `json:"description,omitempty"`
	StepsToReproduce      string       `json:"steps_to_reproduce,omitempty"`
	AdditionalInformation string       `json:"additional_information,omitempty"`
	Project               *Ref         `json:"project,omitempty"`
	Category              *Ref         `json:"category,omitempty"`
	Reporter              *Ref         `json:"reporter,omitempty"`
	Handler               *Ref         `json:"handler,omitempty"`
	Status                *Ref         `json:"status,omitempty"`
	Resolution            *Ref         `json:"resolution,omitempty"`
	Priority              *Ref         `json:"priority,omitempty"`
	Severity              *Ref         `json:"severity,omitempty"`
	Reproducibility       *Ref         `json:"reproducibility,omitempty"`
	CreatedAt             string       `json:"created_at,omitempty"`
	UpdatedAt             string       `json:"updated_at,omitempty"`
	Attachments           []Attachment `json:"attachments,omitempty"`
	Notes                 []Note       `json:"notes,omitempty"`
}

// Project is a project the current user can access.
type Project struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Categories []Ref  `json:"categories,omitempty"`
}

// User is the account the token belongs to.
type User struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	RealName    string `json:"real_name,omitempty"`
	AccessLevel *Ref   `json:"access_level,omitempty"`
}

// Upload is a file sent to Mantis. Content is base64.
type Upload struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}
