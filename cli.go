// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/initializers"
	"github.com/billcycle/billcycle/migrations"
)

// The commands run on the server, for what admin cannot do for itself:
// letting in the first Admin, and an Admin who has lost their password.
//
// They work on the configured database directly, whether or not a server is
// running against it, with the server's own configuration, migrations and
// services, so they cannot disagree with it about the schema or a rule.
// Having the server's configuration and database is the credential, as it is
// for the server itself.
//
// Each answers with its exit status: 0 done, 1 failed, 2 asked wrongly.

// printf writes a line of a command's output. A failed write, stdout closed
// by `| head` say, is ignored: the command has done its work, and the only
// place it could report the failure is the stream that just failed.
func printf(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }

// openDatabase brings up the configured database the way the server does,
// and returns it with the configuration it was opened with and the function
// that closes it.
//
// Logging goes nowhere. A command's output is what it prints, and a failure
// comes back as an error, worded for whoever ran it.
func openDatabase(ctx context.Context) (config.Config, *gorm.DB, func(), error) {
	if err := initializers.LoadEnv(""); err != nil {
		return config.Config{}, nil, nil, err
	}
	cfg := config.Load(thisBuild())
	if _, err := cfg.Validate(); err != nil {
		return config.Config{}, nil, nil, err
	}
	gdb, err := initializers.InitDatabase(ctx, cfg, quiet())
	if err != nil {
		return config.Config{}, nil, nil, err
	}
	closeDB := func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	err = migrations.Run(gdb)
	if err == nil {
		err = migrations.Verify(gdb)
	}
	if err != nil {
		closeDB()
		return config.Config{}, nil, nil, err
	}
	return cfg, gdb, closeDB, nil
}

// quiet is the logger a command gives the services: none.
func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

// failure says what went wrong in the words of the one who ran the command:
// what the API would have told a client is told to them as it is, and
// anything else as it is.
func failure(err error) string {
	if e, ok := apierr.As(err); ok {
		return e.Message
	}
	return err.Error()
}

// sentence is s ended as a sentence is, for a message that goes on after it:
// the API's words end with a full stop, and an error from the database has
// none, so without one the next sentence would run on from it.
func sentence(s string) string {
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "?") || strings.HasSuffix(s, "!") {
		return s
	}
	return s + "."
}
