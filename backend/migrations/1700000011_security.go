package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// v10: holes found by attacking the server.
//
// A rule such as `user = @request.auth.id` is TRUE for a visitor who is not signed in whenever the
// field is empty (the admin broadcast notifications), so every rule now requires a signed-in user.
// Private files (results, voice notes, chat attachments, letterheads) now need a short-lived
// file token of somebody who may see the record.
func init() {
	core.AppMigrations.Register(func(app core.App) error {
		const signedIn = `@request.auth.id != "" && `
		const admin = `@request.auth.role = "admin"`
		own := func(field string) *string {
			return types.Pointer(signedIn + "(" + field + " = @request.auth.id || " + admin + ")")
		}
		set := func(name string, change func(c *core.Collection)) error {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			change(c)
			return app.Save(c)
		}
		protect := func(c *core.Collection, fields ...string) {
			for _, f := range fields {
				if file, ok := c.Fields.GetByName(f).(*core.FileField); ok {
					file.Protected = true
				}
			}
		}

		if err := set("notifications", func(c *core.Collection) {
			read := signedIn + `(user = @request.auth.id || (user = "" && audience = "clinics" && @request.auth.role = "clinic") || (user = "" && audience = "admins" && ` + admin + `))`
			c.ListRule, c.ViewRule = types.Pointer(read), types.Pointer(read)
			c.UpdateRule = nil // the app never edits a notification
			c.DeleteRule = types.Pointer(signedIn + admin)
		}); err != nil {
			return err
		}
		if err := set("users", func(c *core.Collection) {
			c.ListRule, c.ViewRule = own("id"), own("id")
			c.FileToken.Duration = 30 * 60
			protect(c, "letterhead")
		}); err != nil {
			return err
		}
		if err := set("orders", func(c *core.Collection) {
			c.ListRule, c.ViewRule = own("clinic"), own("clinic")
			protect(c, "history_voice", "result_files")
		}); err != nil {
			return err
		}
		if err := set("conversations", func(c *core.Collection) {
			c.ListRule, c.ViewRule = own("clinic"), own("clinic")
		}); err != nil {
			return err
		}
		if err := set("messages", func(c *core.Collection) {
			read := own("conversation.clinic")
			c.ListRule, c.ViewRule = read, read
			c.CreateRule = types.Pointer(*read + ` && @request.body.sender = @request.auth.id && (@request.body.text != "" || @request.body.file:isset = true)`)
			protect(c, "file")
		}); err != nil {
			return err
		}
		if err := set("payments", func(c *core.Collection) {
			c.ListRule, c.ViewRule = own("clinic"), own("clinic")
			c.CreateRule = types.Pointer(signedIn + `((@request.body.clinic = @request.auth.id && @request.body.status:isset = false) || ` + admin + `)`)
		}); err != nil {
			return err
		}
		// lab contact details and card number are for signed-in users, not for the whole internet
		return set("settings", func(c *core.Collection) {
			c.ListRule, c.ViewRule = types.Pointer(signedIn+`id != ""`), types.Pointer(signedIn+`id != ""`)
		})
	}, nil)
}
