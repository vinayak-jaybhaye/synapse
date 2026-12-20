// Web Locks are available on HTTPS and localhost. An IndexedDB read-write
// transaction on a dedicated store also serializes login/logout across tabs
// on local HTTP origins where Web Locks are unavailable.
const LOCK_NAME = "synapse-auth-transition";

function openTransitionDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(LOCK_NAME, 1);
    request.onupgradeneeded = () => request.result.createObjectStore("lock");
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

function withDatabaseTransition<T>(db: IDBDatabase, work: () => Promise<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    const transaction = db.transaction("lock", "readwrite");
    const store = transaction.objectStore("lock");
    let started = false;
    let result: { ok: true; value: T } | { ok: false; error: unknown } | undefined;

    transaction.oncomplete = () => {
      if (!result) reject(new Error("Authentication transition did not complete"));
      else if (result.ok) resolve(result.value);
      else reject(result.error);
    };
    transaction.onabort = () =>
      reject(transaction.error ?? new Error("Authentication transition interrupted"));

    function keepTransactionOpen() {
      // IndexedDB commits automatically without an outstanding request.
      // Use reads in this dedicated store to hold the exclusive transaction
      // until the bounded authentication request has completed.
      const request = store.get(LOCK_NAME);
      request.onsuccess = () => {
        if (!started) {
          started = true;
          void Promise.resolve()
            .then(work)
            .then(
              (value) => {
                result = { ok: true, value };
              },
              (error: unknown) => {
                result = { ok: false, error };
              },
            );
        }
        if (!result) keepTransactionOpen();
      };
    }

    keepTransactionOpen();
  });
}

export async function withAuthTransition<T>(work: () => Promise<T>): Promise<T> {
  if (typeof navigator !== "undefined" && navigator.locks) {
    return navigator.locks.request(LOCK_NAME, work);
  }
  if (typeof indexedDB === "undefined") return work();

  let db: IDBDatabase;
  try {
    db = await openTransitionDatabase();
  } catch {
    // Some browser privacy settings disable IndexedDB. The API still binds
    // requests to cookies, revokes replacements and avoids logout cookie writes.
    return work();
  }
  try {
    return await withDatabaseTransition(db, work);
  } finally {
    db.close();
  }
}
