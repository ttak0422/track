# Reading dashboard

Use [dashboard.md](dashboard.md) as the body of a page and copy [genre-pages.jsonl](data/genre-pages.jsonl) into the vault's `data/` directory. The reading log is an ordinary Markdown table. The charts use ViewSpec and work in the Web reader and static export. The log, the sample records in [books.jsonl](data/books.jsonl) and the grouped totals are independent examples. Update them together when changing a book.

The `notes/` folder illustrates individual book notes. Add the [optional property schema](config.yml.snippet) to `.track/config.yml` to validate fields such as `status`, `pages` and `rating`.

To render any of the self-contained examples from the repository root, run the corresponding command.

```sh
track render --spec examples/reading/genre-treemap.viewspec.json --out /tmp/genre.html
track render --spec examples/reading/genre-bar.viewspec.json --out /tmp/bars.html
track render --spec examples/reading/author-bar.viewspec.json --out /tmp/author.html
```
