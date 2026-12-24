package api

import (
	"path"
	"strconv"
)

// Link is a HAL link. An unset relation has an empty Href.
type Link struct {
	Href  string `json:"href"`
	Title string `json:"title"`
}

// ID returns the numeric ID at the end of the link, or 0.
func (l Link) ID() int {
	n, _ := strconv.Atoi(path.Base(l.Href))
	return n
}

// Text is a formattable (markdown) value.
type Text struct {
	Raw string `json:"raw"`
}

// WorkPackage is the subset of fields the CLI uses.
type WorkPackage struct {
	ID          int    `json:"id"`
	LockVersion int    `json:"lockVersion"`
	Subject     string `json:"subject"`
	Description Text   `json:"description"`
	StartDate   string `json:"startDate"`
	DueDate     string `json:"dueDate"`
	// Date replaces StartDate and DueDate on milestones.
	Date string `json:"date"`
	// EstimatedTime is an ISO 8601 duration.
	EstimatedTime string `json:"estimatedTime"`
	UpdatedAt     string `json:"updatedAt"`
	Links         struct {
		Status   Link   `json:"status"`
		Type     Link   `json:"type"`
		Project  Link   `json:"project"`
		Parent   Link   `json:"parent"`
		Assignee Link   `json:"assignee"`
		Children []Link `json:"children"`
	} `json:"_links"`
}

// Named is any resource identified by ID and name, such as a type or project.
type Named struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Status is a work package status.
type Status struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	IsClosed bool   `json:"isClosed"`
}

// User is an account.
type User struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Activity is a journal entry of a work package.
type Activity struct {
	CreatedAt string `json:"createdAt"`
	Comment   Text   `json:"comment"`
	Links     struct {
		User Link `json:"user"`
	} `json:"_links"`
}

// Relation connects two work packages. Type reads from From to To.
type Relation struct {
	Type        string `json:"type"`
	ReverseType string `json:"reverseType"`
	Links       struct {
		From Link `json:"from"`
		To   Link `json:"to"`
	} `json:"_links"`
}

// Attachment is a file on a work package.
type Attachment struct {
	ID       int    `json:"id"`
	FileName string `json:"fileName"`
	FileSize int64  `json:"fileSize"`
}

// TimeEntry is logged time.
type TimeEntry struct {
	ID      int    `json:"id"`
	SpentOn string `json:"spentOn"`
	// Hours is an ISO 8601 duration.
	Hours   string `json:"hours"`
	Comment Text   `json:"comment"`
	Links   struct {
		Entity   Link `json:"entity"`
		Activity Link `json:"activity"`
		Project  Link `json:"project"`
		User     Link `json:"user"`
	} `json:"_links"`
}
