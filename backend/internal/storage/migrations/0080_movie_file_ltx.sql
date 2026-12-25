-- 自动识别与人工补标分别保存。只对路径最后一段匹配，兼容异平台备份和失联路径。
ALTER TABLE movie_files ADD COLUMN ltx_auto INTEGER NOT NULL DEFAULT 0 CHECK(ltx_auto IN (0,1));
ALTER TABLE movie_files ADD COLUMN ltx_manual INTEGER NOT NULL DEFAULT 0 CHECK(ltx_manual IN (0,1));

-- 先过滤不含标识的路径。json_quote 保护引号等特殊字符，拆分后只读最后一个文件名。
CREATE VIEW movie_file_ltx_names AS
SELECT id FROM movie_files
WHERE coalesce(nullif(original_location,''),location) LIKE '%ltx%'
 AND json_extract('[' || replace(json_quote(replace(coalesce(nullif(original_location,''),location),'\','/')), '/', '","') || ']', '$[#-1]') LIKE '%ltx%';
UPDATE movie_files SET ltx_auto=1 WHERE id IN (SELECT id FROM movie_file_ltx_names);

-- 同时覆盖旧入口的主文件触发器、扫描新增和恢复改名。已确认的同一文件改名保留来源。
CREATE TRIGGER movie_file_ltx_insert AFTER INSERT ON movie_files
WHEN NEW.location LIKE '%ltx%' BEGIN
 UPDATE movie_files SET ltx_auto=1 WHERE id=NEW.id AND EXISTS(SELECT 1 FROM movie_file_ltx_names WHERE id=NEW.id);
END;
CREATE TRIGGER movie_file_ltx_rename AFTER UPDATE OF location ON movie_files
WHEN NEW.ltx_auto=0 AND NEW.location LIKE '%ltx%' AND NEW.location<>OLD.location BEGIN
 UPDATE movie_files SET ltx_auto=1 WHERE id=NEW.id AND EXISTS(SELECT 1 FROM movie_file_ltx_names WHERE id=NEW.id);
END;

-- 仅实际改变有效标记的写入使筛选分页失效，避免普通重扫扰动列表。
CREATE TRIGGER movie_file_ltx_change AFTER UPDATE OF ltx_auto,ltx_manual,trashed_at ON movie_files
WHEN ((NEW.ltx_auto OR NEW.ltx_manual) AND NEW.trashed_at='') <> ((OLD.ltx_auto OR OLD.ltx_manual) AND OLD.trashed_at='') BEGIN
 UPDATE movie_list_revision SET revision=revision+1;
END;
CREATE TRIGGER movie_file_ltx_remove AFTER DELETE ON movie_files
WHEN (OLD.ltx_auto OR OLD.ltx_manual) AND OLD.trashed_at='' BEGIN
 UPDATE movie_list_revision SET revision=revision+1;
END;
