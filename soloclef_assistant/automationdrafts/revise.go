package automationdrafts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_automations/definition"
)

// # Revisions keep the person's edits
//
// The person changes a draft's fields on its card, and the card keeps each
// change on the draft (soloclef_api/internal/automationdrafts, edit.go). The
// model is not told. A revision written from the model's own earlier
// arguments would put back what the person changed. Two rules stop that, as
// for mail drafts (soloclef_assistant/mailtools/revision.go):
//
//   - A revision names the draft_version it was made from. Every draft's
//     result tells the model its version; when the stored draft no longer
//     has it, nothing is stored and the model is shown the draft as it now
//     stands, in the tool's own terms (notebooks and folders by name), with
//     its version, to make its change to (outdated). The store checks the
//     version again in the statement that supersedes the draft (Store.Save),
//     so an edit landing in between is caught too.
//   - A revision is a change, not a rewrite: every argument the model leaves
//     out keeps the current draft's value, and everything on the draft the
//     tool's form does not speak for (whether "ask first" tools run
//     unattended, the step's other settings, the trigger's other keys) is
//     kept exactly as stored (revised).

// fields are a draft's values in the tool's terms: the one agent task and
// the one trigger the tool drafts and the card edits.
type fields struct {
	Name, Description, Task string
	// Cron and Timezone are a schedule's; FolderID an event trigger's. One
	// of the two is set.
	Cron, Timezone string
	FolderID       *int64
	// Reach is documents, web or all.
	Reach                string
	NotebookID, SaveToID *int64
	EmailMe              bool
	Model                string
}

// storedRequest is a create request as it is stored, kept as raw values so
// that what the tool does not change is written back exactly as it was.
type storedRequest = map[string]json.RawMessage

// fieldsOf reads a stored request in the tool's terms; ok is false for a
// request that is not one agent task with one trigger (none is drafted
// otherwise, and the card edits only that shape).
func fieldsOf(request []byte) (f fields, ok bool) {
	var stored struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
		Definition  struct {
			Plan []struct {
				Action string          `json:"action"`
				Params definition.Task `json:"params"`
			} `json:"plan"`
			Execution struct {
				EmailResult bool `json:"email_result"`
			} `json:"execution"`
			Models *definition.Models `json:"models"`
		} `json:"definition"`
		Triggers []struct {
			Type   string          `json:"type"`
			Params json.RawMessage `json:"params"`
		} `json:"triggers"`
	}
	if json.Unmarshal(request, &stored) != nil || len(stored.Definition.Plan) != 1 || len(stored.Triggers) != 1 ||
		stored.Definition.Plan[0].Action != definition.AgentTask {
		return fields{}, false
	}
	task := stored.Definition.Plan[0].Params
	f = fields{Name: stored.Name, Task: task.Query, Reach: "documents", NotebookID: task.NotebookID, SaveToID: task.SaveToNotebookID,
		EmailMe: stored.Definition.Execution.EmailResult}
	if stored.Description != nil {
		f.Description = *stored.Description
	}
	if task.RetrievalScope != nil {
		f.Reach = *task.RetrievalScope
	}
	if stored.Definition.Models != nil {
		f.Model = stored.Definition.Models.Chat
	}
	trigger := stored.Triggers[0]
	switch trigger.Type {
	case definition.TriggerSchedule:
		var params definition.ScheduleParams
		if json.Unmarshal(trigger.Params, &params) != nil {
			return fields{}, false
		}
		f.Cron, f.Timezone = params.Cron, params.Timezone
	case definition.TriggerEvent:
		var params struct {
			EventType string           `json:"event_type"`
			Filter    map[string]int64 `json:"filter"`
		}
		if json.Unmarshal(trigger.Params, &params) != nil || params.EventType != definition.DocumentEnteredFolder || len(params.Filter) != 1 {
			return fields{}, false
		}
		id, found := params.Filter["folder_id"]
		if !found || id <= 0 {
			return fields{}, false
		}
		f.FolderID = &id
	default:
		return fields{}, false
	}
	return f, true
}

// shown is the draft in the tool's own arguments, notebooks and folders by
// name, as the model is shown it to revise.
func (f fields) shown(choices here) map[string]any {
	title := func(id int64, from []Choice, kind string) string {
		for _, choice := range from {
			if choice.ID == id {
				return choice.Title
			}
		}
		return fmt.Sprintf("(a %s no longer listed, id %d; leave this out to keep it)", kind, id)
	}
	out := map[string]any{"name": f.Name, "task": f.Task, "reach": f.Reach, "email_me": f.EmailMe}
	if f.Description != "" {
		out["description"] = f.Description
	}
	if f.FolderID != nil {
		out["when_document_arrives_in_folder"] = title(*f.FolderID, choices.folders, "folder")
	} else {
		out["schedule"] = map[string]string{"cron": f.Cron, "timezone": f.Timezone}
	}
	if f.NotebookID != nil {
		out["answer_only_from_notebook"] = title(*f.NotebookID, choices.notebooks, "notebook")
	}
	if f.SaveToID != nil {
		out["save_results_to_notebook"] = title(*f.SaveToID, choices.notebooks, "notebook")
	}
	if f.Model != "" {
		out["model"] = f.Model
	}
	return out
}

// outdated is the answer to a revision of a version that is not the
// draft's current one: the draft as it now stands, for the model to revise.
// It is JSON, whose encoding escapes angle brackets, so the draft's text
// cannot close the block it is shown in.
func outdated(draftID, version string, current fields, choices here) error {
	shown, err := json.Marshal(current.shown(choices))
	if err != nil {
		return fmt.Errorf("the draft changed since you last saw it and cannot be shown just now; ask the user what to change")
	}
	return fmt.Errorf("nothing was changed: the draft is not as you last saw it (the user may have changed it on its card), or draft_version was missing. "+
		"This is the draft as it now stands, the user's own changes included:\n<current_draft>%s</current_draft>\n"+
		"Make the change the user asked for to THIS version: call %s again with replaces_draft_id=%q, draft_version=%q and only the arguments that change. "+
		"Arguments you leave out keep these values", shown, ToolName, draftID, version)
}

// revised is the stored request with the arguments the call gives written
// over the current values, and every other value kept as stored. problems
// are for the model, naming the argument at fault.
func revised(current []byte, raw []byte, choices here) ([]byte, []string) {
	f, ok := fieldsOf(current)
	if !ok {
		return nil, []string{"this draft is not one this tool can revise; make a new draft without replaces_draft_id"}
	}
	// The arguments given, by name: one left out keeps its value.
	var given map[string]json.RawMessage
	var args arguments
	decoder := json.NewDecoder(bytes.NewReader(raw))
	// A misspelt argument is said, not dropped, as for a new draft (build).
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&args); err != nil {
		return nil, []string{"the arguments could not be read: " + err.Error()}
	}
	if err := json.Unmarshal(raw, &given); err != nil {
		return nil, []string{"the arguments could not be read: " + err.Error()}
	}
	has := func(key string) bool { _, present := given[key]; return present }
	cleared := func(key string) bool { return string(given[key]) == "null" }
	var problems []string
	say := func(format string, values ...any) { problems = append(problems, fmt.Sprintf(format, values...)) }

	if has("name") {
		f.Name = strings.TrimSpace(args.Name)
	}
	if has("description") {
		f.Description = strings.TrimSpace(args.Description)
	}
	if has("task") {
		f.Task = strings.TrimSpace(args.Task)
	}
	if has("reach") && !cleared("reach") {
		switch args.Reach {
		case "documents", "web", "all":
			f.Reach = args.Reach
		default:
			say("reach must be documents, web or all")
		}
	}
	if has("email_me") {
		f.EmailMe = args.EmailMe
	}
	if has("model") {
		f.Model = strings.TrimSpace(args.Model)
	}
	notebook := func(key string, value *string, into **int64) {
		if !has(key) {
			return
		}
		if value == nil {
			*into = nil
			return
		}
		if id, problem := resolve(key, "notebook", *value, choices.notebooks, choices.cut); problem != "" {
			say("%s", problem)
		} else {
			*into = &id
		}
	}
	notebook("answer_only_from_notebook", args.OnlyNotebook, &f.NotebookID)
	notebook("save_results_to_notebook", args.SaveTo, &f.SaveToID)
	// One trigger: naming the other kind replaces the current one.
	switch {
	case args.Schedule != nil && args.Folder != nil:
		say("give schedule or when_document_arrives_in_folder, not both: an automation drafted here has one trigger")
	case args.Schedule != nil:
		f.Cron, f.Timezone, f.FolderID = strings.Join(strings.Fields(args.Schedule.Cron), " "), strings.TrimSpace(args.Schedule.Timezone), nil
	case args.Folder != nil:
		if id, problem := resolve("when_document_arrives_in_folder", "folder", *args.Folder, choices.folders, choices.cut); problem != "" {
			say("%s", problem)
		} else {
			f.FolderID, f.Cron, f.Timezone = &id, "", ""
		}
	}
	if f.Name == "" {
		say("name cannot be empty")
	}
	if f.Task == "" {
		say("task cannot be empty: it is what the assistant is asked at every run")
	}
	if len(problems) > 0 {
		return nil, problems
	}
	request, err := f.writtenOver(current)
	if err != nil {
		return nil, []string{"the draft could not be written: " + err.Error()}
	}
	return request, nil
}

// writtenOver is current with f's values written into the keys the tool's
// form speaks for, and every other key kept exactly as stored. A value set
// to its "none" removes its key, as the card does
// (soloclef_web/lib/automations/draft-fields.ts, requestWithFields).
func (f fields) writtenOver(current []byte) ([]byte, error) {
	var request storedRequest
	if err := json.Unmarshal(current, &request); err != nil {
		return nil, err
	}
	var def storedRequest
	if err := json.Unmarshal(request["definition"], &def); err != nil {
		return nil, err
	}
	var plan []storedRequest
	if err := json.Unmarshal(def["plan"], &plan); err != nil || len(plan) != 1 {
		return nil, fmt.Errorf("the draft has no single step")
	}
	var params storedRequest
	if err := json.Unmarshal(plan[0]["params"], &params); err != nil {
		return nil, err
	}
	var execution storedRequest
	if raw, present := def["execution"]; present {
		if err := json.Unmarshal(raw, &execution); err != nil {
			return nil, err
		}
	}
	if execution == nil {
		execution = storedRequest{}
	}
	var triggers []storedRequest
	if err := json.Unmarshal(request["triggers"], &triggers); err != nil || len(triggers) != 1 {
		return nil, fmt.Errorf("the draft has no single trigger")
	}

	set := func(into storedRequest, key string, value any) {
		encoded, _ := json.Marshal(value)
		into[key] = encoded
	}
	setOrDrop := func(into storedRequest, key string, value *int64) {
		if value == nil {
			delete(into, key)
		} else {
			set(into, key, *value)
		}
	}
	set(request, "name", f.Name)
	set(def, "name", f.Name)
	if f.Description == "" {
		set(request, "description", nil)
	} else {
		set(request, "description", f.Description)
	}
	set(params, "query", f.Task)
	if f.Reach == "documents" {
		delete(params, "retrieval_scope")
	} else {
		set(params, "retrieval_scope", f.Reach)
	}
	setOrDrop(params, "notebook_id", f.NotebookID)
	setOrDrop(params, "save_to_notebook_id", f.SaveToID)
	set(execution, "email_result", f.EmailMe)
	if f.Model == "" {
		delete(def, "models")
	} else {
		set(def, "models", definition.Models{Chat: f.Model})
	}
	if f.FolderID != nil {
		set(triggers[0], "type", definition.TriggerEvent)
		set(triggers[0], "params", definition.EventParams{EventType: definition.DocumentEnteredFolder, Filter: map[string]any{"folder_id": *f.FolderID}})
	} else {
		set(triggers[0], "type", definition.TriggerSchedule)
		set(triggers[0], "params", definition.ScheduleParams{Cron: f.Cron, Timezone: f.Timezone})
	}
	set(plan[0], "params", params)
	set(def, "plan", plan)
	set(def, "execution", execution)
	set(request, "definition", def)
	set(request, "triggers", triggers)
	return json.Marshal(request)
}
