package sqlconsole

import "testing"

func TestSplit(t *testing.T) {
	script := `
SELECT 'a;b' AS v;
-- comment ;
SELECT 1;
CREATE TRIGGER trg AFTER INSERT ON t BEGIN
  UPDATE t SET a = 1;
  INSERT INTO t(a) VALUES ('x;y');
END;
SELECT ";";
`
	parts, err := Split(script)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 4 {
		t.Fatalf("got %d parts: %#v", len(parts), parts)
	}
	if !IsReadOnly(parts[0]) || !IsReadOnly(parts[1]) || !IsReadOnly(parts[3]) {
		t.Fatalf("expected selects to be read only: %#v", parts)
	}
	if IsReadOnly(parts[2]) {
		t.Fatal("trigger should not be read only")
	}
	if _, err := Split(`SELECT 'unterminated`); err == nil {
		t.Fatal("expected unclosed string error")
	}
}

func TestBeginTransactionIsNotTrigger(t *testing.T) {
	parts, err := Split("BEGIN IMMEDIATE; UPDATE t SET a = 1; COMMIT;")
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 3 {
		t.Fatalf("%#v", parts)
	}
}

func TestDangerous(t *testing.T) {
	if !Dangerous("ATTACH DATABASE 'x' AS other") {
		t.Fatal("attach")
	}
	if Dangerous("SELECT 'attach' ") {
		t.Fatal("word inside string")
	}
	if !DDL("ALTER TABLE posts ADD COLUMN x TEXT") {
		t.Fatal("ddl")
	}
}
