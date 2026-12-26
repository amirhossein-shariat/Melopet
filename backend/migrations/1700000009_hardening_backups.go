package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// v8:
//   - a clinic can no longer change its own mobile number (it is the login identity, verified
//     by SMS only at sign-up); the lab admin still can
//   - a daily database + files backup, the last 7 are kept (Dashboard → Settings → Backups)
func init() {
	core.AppMigrations.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		users.UpdateRule = types.Pointer(`(id = @request.auth.id && @request.body.role:isset = false && @request.body.approved:isset = false && @request.body.username:isset = false && @request.body.mobile:isset = false) || ` + ruleAdmin)
		if err := app.Save(users); err != nil {
			return err
		}
		settings := app.Settings()
		if settings.Backups.Cron == "" {
			settings.Backups.Cron = "30 22 * * *" // UTC = 02:00 in Tehran
			settings.Backups.CronMaxKeep = 7
			return app.Save(settings)
		}
		return nil
	}, nil)
}
