-- Project search's strong title matches (FR-10.3, slice 29.4): StrongTitleMatches compares
-- fold_name(title) for equality and a prefix. Without an index it folds every project's title on
-- each search (about 10 ms at 1,000 projects under make loadtest, growing with the table). The
-- same expression index profiles have (000030), with text_pattern_ops for the LIKE prefix.
CREATE INDEX projects_folded_title_idx ON projects (fold_name(title) text_pattern_ops);
