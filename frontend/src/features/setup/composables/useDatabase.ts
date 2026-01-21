// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef } from "vue";
import { useI18n } from "vue-i18n";

import type { SetupState } from "@/stores/adminSession";

// The engines Settings › Server has words for. Another is said by the name the server gives it.
const ENGINES = ["sqlite", "postgres", "mysql", "mariadb"];

export interface DatabaseWords {
  // engine is the database's engine by its name: "MariaDB".
  engine: ComputedRef<string>;
  // from is where it came from, as the last step lists it: "MariaDB, billcycle on db.example.lan, from the server's
  // environment".
  from: ComputedRef<string>;
  // variables are the ones in the server's environment that set it, which a file needs fewer of.
  variables: ComputedRef<string[]>;
}

// useDatabase says in words the database the server's environment gave BillCycle, as setup's first and last steps do:
// its engine, its name, and the server it is on unless it is a file. Each is "" while there is none to say.
export function useDatabase(database: () => SetupState["database"]): DatabaseWords {
  const { t } = useI18n();
  const engine = computed(() => {
    const d = database();
    return !d ? "" : ENGINES.includes(d.engine) ? t(`server.engines.${d.engine}`) : d.engine;
  });
  return {
    engine,
    from: computed(() => {
      const d = database();
      if (!d) {
        return "";
      }
      const parts = { engine: engine.value, name: d.name, host: d.host };
      return d.host ? t("setup.databaseFromOn", parts) : t("setup.databaseFromFile", parts);
    }),
    variables: computed(() =>
      database()?.host ? ["DB_DRIVER", "DB_HOST", "DB_NAME", "DB_USER", "DB_PASSWORD"] : ["DB_DRIVER", "DB_NAME"],
    ),
  };
}
