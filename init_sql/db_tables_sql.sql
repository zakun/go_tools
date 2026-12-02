-- ============================================================
-- go_tools 建表语句
-- 依据 models 包（user / profile / question）与 import_question.GetSubjectKey 反推
-- 生成时间：2026-12-01
-- 字符集：utf8mb4 / utf8mb4_general_ci（兼容 MySQL 5.7 / 8.0）
-- 说明：所有表名、`key`、`option`、`from` 等保留字均已加反引号，
--       手写 SQL 时同样必须加反引号。
-- ============================================================


-- ------------------------------------------------------------
-- 1. user：models.User（含 gorm.Model，软删除）
-- ------------------------------------------------------------
CREATE TABLE `user` (
  `id`         bigint unsigned NOT NULL AUTO_INCREMENT,
  `name`       varchar(64)     NOT NULL DEFAULT '' COMMENT '用户名',
  `email`      varchar(128)    NOT NULL DEFAULT '' COMMENT '邮箱',
  `created_at` datetime(3)     NULL,
  `updated_at` datetime(3)     NULL,
  `deleted_at` datetime(3)     NULL,
  PRIMARY KEY (`id`),
  KEY `idx_user_deleted_at` (`deleted_at`),
  KEY `idx_user_email` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='用户';


-- ------------------------------------------------------------
-- 2. profile：models.Profile（含 gorm.Model，软删除）
--    user 与 profile 靠 user_id 关联，未建外键；
--    若业务是严格一对一，可把 idx_profile_user_id 改为唯一索引。
-- ------------------------------------------------------------
CREATE TABLE `profile` (
  `id`              bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id`         bigint unsigned NOT NULL DEFAULT 0 COMMENT '关联 user.id',
  `identify_number` varchar(64)     NOT NULL DEFAULT '' COMMENT '证件号',
  `created_at`      datetime(3)     NULL,
  `updated_at`      datetime(3)     NULL,
  `deleted_at`      datetime(3)     NULL,
  PRIMARY KEY (`id`),
  KEY `idx_profile_user_id` (`user_id`),
  KEY `idx_profile_deleted_at` (`deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='用户资料';


-- ------------------------------------------------------------
-- 3. subject：科目字典
--    名称来源：runtime/xlsx 下的 Excel 文件名（去 .xlsx），
--    由 import_question.GetSubjectKey 按 name 等值查询取 key。
--    `key` 唯一；name 因允许重复，只建普通索引。
-- ------------------------------------------------------------
CREATE TABLE `subject` (
  `id`   bigint unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(64)     NOT NULL DEFAULT '' COMMENT '科目名称，须与导入 Excel 文件名(去 .xlsx)完全一致',
  `key`  varchar(64)     NOT NULL DEFAULT '' COMMENT '科目标识，导入时写入 question.subject_key',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_subject_key` (`key`),
  KEY `idx_subject_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='科目字典';


-- ------------------------------------------------------------
-- 4. question：models.Question（无 gorm.Model，Id 自增，addtime 存 Unix 秒）
--    注意：`option`、`from` 为 MySQL 保留字，务必带反引号；
--          analysis 与 analyze 同时存在，系历史遗留重复字段。
-- ------------------------------------------------------------
CREATE TABLE `question` (
  `id`           bigint unsigned NOT NULL AUTO_INCREMENT,
  `subject_key`  varchar(64)     NOT NULL DEFAULT ''  COMMENT '科目标识，对应 subject.key',
  `type`         tinyint         NOT NULL DEFAULT 0   COMMENT '题型:1单选 2多选 3判断 5填空',
  `question`     text            NULL                 COMMENT '题干',
  `content`      text            NULL                 COMMENT '题干正文',
  `option`       text            NULL                 COMMENT '选项文本(多选用\n分隔,判断题用|分隔)',
  `option_num`   tinyint         NOT NULL DEFAULT 0   COMMENT '选项数量',
  `options`      text            NULL                 COMMENT '选项 JSON,如 [{"k":"A","c":"..."}]',
  `answer`       varchar(255)    NOT NULL DEFAULT ''  COMMENT '答案 JSON,如 ["A","B"] / ["t"]',
  `result`       varchar(64)     NOT NULL DEFAULT ''  COMMENT '答案序号,如 1,2',
  `analysis`     text            NULL                 COMMENT '解析',
  `analyze`      text            NULL                 COMMENT '解析(冗余字段,与模型一致)',
  `status`       tinyint         NOT NULL DEFAULT 1   COMMENT '状态',
  `uid`          int             NOT NULL DEFAULT 0   COMMENT '创建人 uid',
  `q_type`       smallint        NOT NULL DEFAULT 0   COMMENT '题库题型 id:33单选 34多选 28判断',
  `addtime`      bigint          NOT NULL DEFAULT 0   COMMENT '创建时间(Unix 秒)',
  `from`         varchar(32)     NOT NULL DEFAULT ''  COMMENT '来源标识',
  PRIMARY KEY (`id`),
  KEY `idx_question_subject_key` (`subject_key`),
  KEY `idx_question_q_type` (`q_type`),
  KEY `idx_question_status` (`status`),
  KEY `idx_question_uid` (`uid`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='题库题目';


-- ------------------------------------------------------------
-- 5. x_question：题库题目的临时处理表
--    用途：存放需要做批量清洗/比对/改写的临时数据（如 x-question 命令
--          处理题干 title、回查答案等），不是业务主表，可随时清空重建。
--    与 question 结构基本一致，但不保留 question 列，题干只用下面 3 个字段承载：
--      question_id  ← question.id
--      title        ← question.question（清洗后的题干也写这里）
--      origin_title ← question.question（原始题干，供反复清洗时取基准）
--    注意：`option`、`from`、`type`、`status`、`analyze` 为保留字，须加反引号。
-- ------------------------------------------------------------
CREATE TABLE `x_question` (
  `id`           bigint unsigned NOT NULL AUTO_INCREMENT,
  `question_id`  bigint unsigned NULL                COMMENT '源题目 id(冗余 question.id)',
  `subject_key`  varchar(64)     NOT NULL DEFAULT '' COMMENT '科目标识，对应 subject.key',
  `type`         tinyint         NOT NULL DEFAULT 0  COMMENT '题型:1单选 2多选 3判断 5填空',
  `title`        text            NULL                COMMENT '题干(冗余字段,取自question)',
  `origin_title` text            NULL                COMMENT '原题干(冗余 question.question)',
  `content`      text            NULL                COMMENT '题干正文',
  `option`       text            NULL                COMMENT '选项文本(多选用\n分隔,判断题用|分隔)',
  `option_num`   tinyint         NOT NULL DEFAULT 0  COMMENT '选项数量',
  `options`      text            NULL                COMMENT '选项 JSON,如 [{"k":"A","c":"..."}]',
  `answer`       varchar(255)    NOT NULL DEFAULT '' COMMENT '答案 JSON,如 ["A","B"] / ["t"]',
  `result`       varchar(64)     NOT NULL DEFAULT '' COMMENT '答案序号,如 1,2',
  `analysis`     text            NULL                COMMENT '解析',
  `analyze`      text            NULL                COMMENT '解析(冗余字段,与模型一致)',
  `status`       tinyint         NOT NULL DEFAULT 1  COMMENT '状态',
  `uid`          int             NOT NULL DEFAULT 0  COMMENT '创建人 uid',
  `q_type`       smallint        NOT NULL DEFAULT 0  COMMENT '题库题型 id:33单选 34多选 28判断',
  `addtime`      bigint          NOT NULL DEFAULT 0  COMMENT '创建时间(Unix 秒)',
  `from`         varchar(32)     NOT NULL DEFAULT '' COMMENT '来源标识',
  PRIMARY KEY (`id`),
  KEY `idx_question_subject_key` (`subject_key`),
  KEY `idx_question_q_type` (`q_type`),
  KEY `idx_question_status` (`status`),
  KEY `idx_question_uid` (`uid`),
  KEY `idx_x_question_question_id` (`question_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='题库题目(临时数据处理)';


-- ============================================================
-- 附：已存在旧表时只补索引（按需执行，勿重复执行）
-- ------------------------------------------------------------
-- ALTER TABLE `subject`
--   ADD UNIQUE KEY `uk_subject_key` (`key`),
--   ADD KEY `idx_subject_name` (`name`);
--
-- x_question 旧表补冗余字段（2026-12-02，勿重复执行）
-- ALTER TABLE `x_question`
--   ADD COLUMN `title`        text NULL COMMENT '题干(冗余字段,取自question)'            AFTER `question`,
--   ADD COLUMN `origin_title` text NULL COMMENT '原题干(冗余 question.question)'        AFTER `title`;
-- ALTER TABLE `x_question`
--   ADD COLUMN `question_id`  bigint unsigned NULL COMMENT '源题目 id(冗余 question.id)' AFTER `id`,
--   ADD KEY `idx_x_question_question_id` (`question_id`);
--
-- x_question 去掉 question 列，题干改由 title / origin_title 承载（2026-12-02，勿重复执行）
-- 执行前须确认无数据丢失：
--   SELECT COUNT(*) FROM `x_question`
--    WHERE NOT (`question` <=> `title`) OR NOT (`question` <=> `origin_title`);  -- 应为 0
-- ALTER TABLE `x_question` DROP COLUMN `question`;
--
-- 科目初始化数据见同目录 subject_init.sql
-- ============================================================
