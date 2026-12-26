-- +goose Up
-- The lists people choose from, managed by administrators.
CREATE TABLE tags (
  kind         text NOT NULL CHECK (kind IN ('loader','game_version','category','disclosure')),
  id           text NOT NULL,
  name         text NOT NULL,
  description  text NOT NULL DEFAULT '',
  icon         text NOT NULL DEFAULT '',  -- SVG that cleanIcon wrote
  types        text[] NOT NULL DEFAULT '{}',  -- project types it is offered for; empty for all
  position     int NOT NULL DEFAULT 0,
  PRIMARY KEY (kind, id)
);
INSERT INTO tags (kind, id, name, description, icon, types, position) VALUES
  ('loader', 'fabric', 'Fabric', '', '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M2.5 5.5 9 2l4.5 3v5L7 14l-4.5-3.5ZM2.5 5.5 7 9l6.5-4M7 9v5M4.7 4.3 9.2 7.6M6.9 3.2l4.5 3.1"/></svg>', '{mod,modpack}', 0),
  ('loader', 'neoforge', 'NeoForge', '', '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M2 3h12v3l-3 2v2l2 1.5V14H3v-2.5L5 10V8L2 6ZM6 5.5h.5M9.5 5.5h.5"/></svg>', '{mod,modpack}', 1),
  ('loader', 'forge', 'Forge', '', '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M1.5 4H5v-.5h9.5V6L11 8v2.5l1.5 3h-8l1.5-3V8L1.5 5.5Z"/></svg>', '{mod,modpack}', 2),
  ('loader', 'quilt', 'Quilt', '', '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M2.5 2.5h11v11h-11ZM8 2.5v11M2.5 8h11M4.5 4.5 6 6M10 10l1.5 1.5"/></svg>', '{mod,modpack}', 3),
  ('loader', 'paper', 'Paper', '', '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M14 2 1.8 7l3.7 2L14 2 7.5 10l4 2.5ZM5.5 9v4.5l2-3.5"/></svg>', '{plugin}', 4),
  ('loader', 'spigot', 'Spigot', '', '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M2 5h7a4 4 0 0 1 4 4v1.5h-3V9H2ZM6 5V2.5M4 2.5h4M11.5 13v1"/></svg>', '{plugin}', 5),
  ('loader', 'vanilla', 'No loader', '', '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M8 1.8 14 5v6l-6 3.2L2 11V5ZM2 5l6 3.2L14 5M8 8.2v6"/></svg>', '{resourcepack,datapack,modpack}', 6),
  ('category', 'adventure', 'Adventure', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'building', 'Building and decoration', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'cursed', 'Cursed', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'economy', 'Economy', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'equipment', 'Equipment', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'food', 'Food', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'game-mechanics', 'Game mechanics', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'library', 'Library', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'magic', 'Magic', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'management', 'Management', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'minigame', 'Minigame', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'mobs', 'Mobs', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'optimization', 'Optimization', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'social', 'Social', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'storage', 'Storage', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'technology', 'Technology', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'transportation', 'Transportation', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'utility', 'Utility', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'world-generation', 'World generation', '', '', '{mod,plugin,modpack,datapack}', 0),
  ('category', 'audio', 'Audio', '', '', '{resourcepack}', 0),
  ('category', 'fonts', 'Fonts', '', '', '{resourcepack}', 0),
  ('category', 'interface', 'Interface', '', '', '{resourcepack}', 0),
  ('category', 'models', 'Models', '', '', '{resourcepack}', 0),
  ('category', 'realistic', 'Realistic', '', '', '{resourcepack}', 0),
  ('category', 'simple', 'Simple', '', '', '{resourcepack}', 0),
  ('category', 'themed', 'Themed', '', '', '{resourcepack}', 0),
  ('disclosure', 'ai-content', 'Made with generative AI', 'A good part of the code, pictures, sound or text comes from a generative model.', '', '{}', 0),
  ('disclosure', 'data-collection', 'Sends data', 'Contacts a server or collects data about the player or the server it runs on.', '', '{}', 1),
  ('disclosure', 'paid-content', 'Paid content', 'Parts of it cost money, or it advertises something that does.', '', '{}', 2),
  ('disclosure', 'advantage', 'Advantage over others', 'Shows or does things that other players on the same server cannot.', '', '{}', 3),
  ('disclosure', 'intense', 'Frightening or violent', 'Contains horror, gore or flashing pictures.', '', '{}', 4),
  ('disclosure', 'archived', 'No longer maintained', 'Its makers do not plan further versions.', '', '{}', 5);
INSERT INTO tags (kind, id, name) SELECT 'game_version', v, v FROM unnest(ARRAY[
  '26.1', '1.21.11', '1.21.10', '1.21.9', '1.21.8', '1.21.7', '1.21.6', '1.21.5', '1.21.4', '1.21.3', '1.21.2', '1.21.1',
  '1.21', '1.20.6', '1.20.5', '1.20.4', '1.20.3', '1.20.2', '1.20.1', '1.20', '1.19.4', '1.19.3', '1.19.2', '1.19.1',
  '1.19', '1.18.2', '1.18.1', '1.18', '1.17.1', '1.17', '1.16.5', '1.16.4', '1.16.3', '1.16.2', '1.16.1', '1.16',
  '1.15.2', '1.15.1', '1.15', '1.14.4', '1.14.3', '1.14.2', '1.14.1', '1.14', '1.13.2', '1.13.1', '1.13', '1.12.2',
  '1.12.1', '1.12', '1.11.2', '1.10.2', '1.9.4', '1.8.9', '1.8.8', '1.8', '1.7.10']) v;
-- What people had typed by hand before there were lists.
INSERT INTO tags (kind, id, name) SELECT DISTINCT 'game_version', game_version, game_version FROM version_game_versions
  ON CONFLICT DO NOTHING;
INSERT INTO tags (kind, id, name, position) SELECT DISTINCT 'loader', loader, loader, 100 FROM version_loaders
  ON CONFLICT DO NOTHING;

CREATE TABLE project_tags (
  project_id  uuid NOT NULL REFERENCES projects(id),
  kind        text NOT NULL CHECK (kind IN ('category','disclosure')),
  tag_id      text NOT NULL,
  featured    boolean NOT NULL DEFAULT false,
  note        text NOT NULL DEFAULT '',
  PRIMARY KEY (project_id, kind, tag_id),
  FOREIGN KEY (kind, tag_id) REFERENCES tags (kind, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX project_tags_tag ON project_tags (kind, tag_id);

CREATE INDEX version_dependencies_target ON version_dependencies (target_project_id);
-- What was done to something that has no uuid.
ALTER TABLE audit_log ADD COLUMN detail text NOT NULL DEFAULT '';
