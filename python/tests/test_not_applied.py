from lcextension.messages import Response
from lcextension.schema import RequestSchema


def test_not_applied_is_sent_only_with_an_error():
    assert Response(error="refused", not_applied=True).toJSON()["not_applied"] is True
    # No mark means that the outcome is not known: the field is absent, never guessed.
    assert "not_applied" not in Response(error="refused").toJSON()
    assert "not_applied" not in Response(data={"id": 1}, not_applied=True).toJSON()


def test_read_only_is_off_unless_the_extension_says_so():
    assert RequestSchema().serialize()["is_read_only"] is False
    assert RequestSchema(IsReadOnly=True).serialize()["is_read_only"] is True
