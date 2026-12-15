DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM tags) OR EXISTS (SELECT 1 FROM smart_filters) THEN
        RAISE EXCEPTION 'Tags and smart filters must be empty before downgrading';
    END IF;
END;
$$;

DROP TABLE smart_filters;
DROP TABLE folder_tags;
DROP TABLE file_tags;
DROP TABLE tags;
