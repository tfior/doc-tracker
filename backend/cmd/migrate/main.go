// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Command migrate applies any new migrations to the database and exits. The
// server does the same when it starts.
package main

import (
	"log"

	"github.com/tfior/doc-tracker/platform"
)

func main() {
	if err := platform.RunMigrations(platform.LoadConfig()); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}
}
