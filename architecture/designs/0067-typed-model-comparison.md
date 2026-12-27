---
design: 67
issue: 67
title: Compare model structures without YAML
---

# Design 0067: Compare model structures without YAML

## Problem

The `record` layer encoded two models as YAML and compared the bytes.
A new order of a list then needed a design record, although no permission changed.
The layer used the YAML module only for this comparison.

## Design

The `model` layer compares two typed models.
It ignores the order of each list and the descriptive text.
An omitted list is the same as an empty list.

A relationship is an item and not only a pair of endpoints.
Thus a second relationship between the same two endpoints is a structural change.

The `record` layer calls this comparison and no longer imports the YAML module.
The model removes that permission from the layer and the component.

## Alternatives

- Sort the lists and keep the YAML encoding. The `record` layer then keeps a dependency that it does not need.
- Use `github.com/google/go-cmp`. Its documentation limits the library to tests.
