---
status: accepted
date: 2026-12-26
---

# Files are sealed in an object store

## Context

Receipts of tax marks, and later documents of contracts, are files of up to 10 MiB with personal data. A person can delete them, and a deletion of an account takes them along.

## Options

- PostgreSQL: one backup, but every dump grows with the files.
- A volume: no further service, but one that every replica of the server has to mount.
- An S3 store with the files as uploaded: whoever administers the store reads them.
- An S3 store with sealed files: the store holds bytes that only the installation opens.

## Decision

The server seals each file with the key of the installation and keeps it in an S3 store, or in a folder for development. A file is a PDF, JPEG or PNG of at most 10 MiB, checked by its content. The bucket has no versioning and no lock. The database lists the object of every deleted row in `file_deletions`, and the server deletes it from the store. Every table with an `object_key` has a trigger that fills this list, also for a cascade. Without a store, Cashflut takes no file and everything else works.

## Consequences

- A restore needs the database, the bucket and `CASHFLUT_SECRETS_ENCRYPTION_KEY`.
- A search in the content of a file is not possible without opening each one.
- The server holds a file in memory to seal and open it.
