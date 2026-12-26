package migrations

import "github.com/pocketbase/pocketbase/core"

// v9: ready for release
//   - clinics sign in with a password, so a sign-in lasts 90 days (renewed each time the app opens)
//   - the sample lab contact details of the first seed are removed (the app hides empty fields;
//     the lab enters the real ones in the admin panel). Values somebody already changed are kept.
func init() {
	core.AppMigrations.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		users.AuthToken.Duration = 90 * 24 * 60 * 60
		if err := app.Save(users); err != nil {
			return err
		}
		settings, err := app.FindAllRecords("settings")
		if err != nil {
			return err
		}
		placeholders := map[string]string{
			"phone":         "021-00000000",
			"mobile":        "09120000000",
			"address":       "تهران، ... (آدرس آزمایشگاه را از پنل ادمین ویرایش کنید)",
			"instagram":     "melopet.lab",
			"working_hours": "شنبه تا پنجشنبه ۸ تا ۲۰",
		}
		for _, r := range settings {
			for field, sample := range placeholders {
				if r.GetString(field) == sample {
					r.Set(field, "")
				}
			}
			if err := app.Save(r); err != nil {
				return err
			}
		}
		return nil
	}, nil)
}
