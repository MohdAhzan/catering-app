-- Built-in permissions, roles and starter master data (all editable in the app).

INSERT INTO permissions (sort, key, grp, description) VALUES
 (10,'events.create','Events','Create events'),
 (11,'events.view_all','Events','See every event'),
 (12,'events.view_assigned','Events','See only events assigned to them'),
 (13,'events.update','Events','Edit any event detail, price and status'),
 (14,'events.update_assigned','Events','Edit venue, time, guests and notes on their events'),
 (15,'events.delete','Events','Cancel or delete events'),
 (16,'events.assign','Events','Assign and transfer events'),
 (17,'events.view_financials','Events','See event price, balance and profit'),
 (18,'event_items.manage','Events','Add catalog items to events'),
 (19,'event_items.override_price','Events','Give an event a negotiated item price'),
 (20,'customers.view','Customers','See customers'),
 (21,'customers.manage','Customers','Add and edit customers'),
 (30,'items.view','Catalog','See the item catalog'),
 (31,'items.create','Catalog','Add catalog items'),
 (32,'items.update','Catalog','Edit items, prices, categories and units'),
 (33,'items.delete','Catalog','Deactivate catalog items'),
 (40,'expenses.create','Expenses','Record event expenses'),
 (41,'expenses.view','Expenses','See event expenses'),
 (42,'expenses.update','Expenses','Edit event expenses'),
 (43,'expenses.delete','Expenses','Delete event expenses'),
 (44,'business_expenses.view','Expenses','See business-wide expenses'),
 (45,'business_expenses.manage','Expenses','Record and edit business-wide expenses'),
 (50,'payments.create','Payments','Record customer payments'),
 (51,'payments.view','Payments','See customer payments'),
 (52,'payments.update','Payments','Refund and correct payments'),
 (60,'invoices.create','Invoices','Generate invoices'),
 (61,'invoices.view','Invoices','See invoices and their history'),
 (62,'invoices.update','Invoices','Revise and cancel invoices'),
 (63,'invoices.finalize','Invoices','Finalize and issue invoices'),
 (64,'invoices.print','Invoices','Download and print invoices'),
 (70,'reports.view','Reports','See business financial reports'),
 (71,'reports.export','Reports','Export reports to PDF and CSV'),
 (80,'users.view','Team','See team members'),
 (81,'users.create','Team','Add team members'),
 (82,'users.update','Team','Edit team members'),
 (83,'users.delete','Team','Deactivate team members'),
 (84,'roles.manage','Team','Change what each role can do'),
 (90,'audit_logs.view','System','See the business activity log'),
 (91,'settings.manage','System','Change business settings');

INSERT INTO roles (key, name, description, is_system, is_owner) VALUES
 ('partner','Partner','Full control of the business',true,true),
 ('admin','Administrator','Runs daily operations',true,false),
 ('sub_admin','Event Manager','Manages the events assigned to them',true,false),
 ('viewer','View Only','Can look at assigned events, not change them',true,false);

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p
WHERE r.key='admin' AND p.key NOT IN ('settings.manage','roles.manage','users.delete','events.view_assigned','events.update_assigned');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, k FROM roles r CROSS JOIN unnest(ARRAY[
 'events.view_assigned','events.update_assigned','event_items.manage','items.view',
 'expenses.create','expenses.view','expenses.update']) k
WHERE r.key='sub_admin';

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, k FROM roles r CROSS JOIN unnest(ARRAY['events.view_assigned','items.view','expenses.view']) k
WHERE r.key='viewer';

INSERT INTO units (sort, name) VALUES
 (1,'plate'),(2,'person'),(3,'kg'),(4,'litre'),(5,'piece'),(6,'batch'),(7,'fixed');

INSERT INTO item_categories (sort, name) VALUES
 (1,'Main course'),(2,'Rice'),(3,'Snacks'),(4,'Beverages'),(5,'Desserts'),(6,'Meat & seafood'),
 (7,'Vegetables'),(8,'Labour'),(9,'Equipment'),(10,'Transportation'),(11,'Services');

INSERT INTO expense_categories (sort, name, scope, report_group) VALUES
 (1,'Groceries','event','groceries'),(2,'Vegetables','event','groceries'),(3,'Meat','event','groceries'),
 (4,'Seafood','event','groceries'),(5,'Dairy','event','groceries'),(6,'Spices','event','groceries'),
 (7,'Cooking supplies','event','groceries'),(8,'Labour','event','labour'),
 (9,'Transportation','event','transport'),(10,'Fuel','both','transport'),(11,'Vehicle rental','event','transport'),
 (12,'Equipment rental','event','equipment'),(13,'Decorations','event','other'),(14,'Packaging','event','other'),
 (15,'Electricity','both','overhead'),(16,'Water','both','overhead'),
 (17,'Miscellaneous','both','miscellaneous'),
 (30,'Rent','business','overhead'),(31,'Salaries','business','labour'),(32,'Internet & phone','business','overhead'),
 (33,'Software','business','overhead'),(34,'Vehicle maintenance','business','transport'),
 (35,'Insurance','business','overhead'),(36,'Equipment purchase','business','equipment'),
 (37,'Repairs','business','equipment'),(38,'Marketing','business','overhead'),(39,'Administration','business','overhead');
