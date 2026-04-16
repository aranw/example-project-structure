-- Seed data for local development. Idempotent — safe to run repeatedly.
-- Assumes migrations have already run (the server applies them on startup).

INSERT INTO authors (id, name, bio) VALUES
    ('cda0772c-9b5c-4961-948d-f386ec311395', 'Ursula K. Le Guin',   'American author of speculative fiction.'),
    ('3351b269-881b-411d-a0ab-ac6c394a0c90', 'N. K. Jemisin',       'Author of The Broken Earth trilogy.'),
    ('919582a7-e288-4c3b-bcf8-829af819a5dd', 'Alan A. A. Donovan',  'Co-author of The Go Programming Language.')
ON CONFLICT (id) DO NOTHING;

INSERT INTO genres (id, name, slug) VALUES
    ('867bea26-117d-4031-9e9b-b90330d8084f', 'Science Fiction', 'science-fiction'),
    ('477402dd-b3ea-421c-8e86-37ced622159f', 'Fantasy',         'fantasy'),
    ('b16ea0fb-ff1e-4fd3-90c4-027d838f41b0', 'Technical',       'technical')
ON CONFLICT (id) DO NOTHING;

INSERT INTO books (id, title, isbn, published_at, price_cents, author_id, genre_id) VALUES
    ('d2b7256a-a333-490c-b768-bc6b0dacca53', 'The Left Hand of Darkness', '9780441478125', '1969-03-01', 1299,
        'cda0772c-9b5c-4961-948d-f386ec311395',
        '867bea26-117d-4031-9e9b-b90330d8084f'),
    ('6582c09a-b29c-4089-8d22-f9dfba078a1f', 'A Wizard of Earthsea',      '9780547773742', '1968-01-01',  999,
        'cda0772c-9b5c-4961-948d-f386ec311395',
        '477402dd-b3ea-421c-8e86-37ced622159f'),
    ('2942867b-3a18-4cae-99e1-2f2816110b07', 'The Fifth Season',          '9780316229296', '2015-08-04', 1499,
        '3351b269-881b-411d-a0ab-ac6c394a0c90',
        '477402dd-b3ea-421c-8e86-37ced622159f'),
    ('23d86a28-73d6-4a08-b047-21ca629ef89f', 'The Go Programming Language', '9780134190440', '2015-10-26', 3999,
        '919582a7-e288-4c3b-bcf8-829af819a5dd',
        'b16ea0fb-ff1e-4fd3-90c4-027d838f41b0')
ON CONFLICT (id) DO NOTHING;
