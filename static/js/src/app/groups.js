var groups = []

// Save attempts to POST or PUT to /groups/
function save(id) {
    var targets = []
    $.each($("#targetsTable").DataTable().rows().data(), function (i, target) {
        targets.push({
            first_name: unescapeHtml(target[0]),
            last_name: unescapeHtml(target[1]),
            email: unescapeHtml(target[2]),
            position: unescapeHtml(target[3])
        })
    })
    var group = {
        name: $("#name").val(),
        targets: targets,
        tags: getTagInput("#tags")
    }
    // Submit the group
    if (id != -1) {
        // If we're just editing an existing group,
        // we need to PUT /groups/:id
        group.id = id
        api.groupId.put(group)
            .done(function (data) {
                successFlash("Group updated successfully!")
                load()
                dismiss()
                hideModal()
            })
            .fail(function (data) {
                modalError(data.responseJSON.message)
            })
    } else {
        // Else, if this is a new group, POST it
        // to /groups
        api.groups.post(group)
            .done(function (data) {
                successFlash("Group added successfully!")
                load()
                dismiss()
                hideModal()
            })
            .fail(function (data) {
                modalError(data.responseJSON.message)
            })
    }
}

function dismiss() {
    $("#targetsTable").dataTable().DataTable().clear().draw()
    $("#name").val("")
    clearTagInput("#tags")
    $("#modal\\.flashes").empty()
}

function edit(id) {
    targets = $("#targetsTable").dataTable({
        destroy: true, // Destroy any other instantiated table - http://datatables.net/manual/tech-notes/3#destroy
        columnDefs: [{
            orderable: false,
            targets: "no-sort"
        }]
    })
    $("#modalSubmit").unbind('click').click(function () {
        save(id)
    })
    initTagInput("#tags", "#modal")
    if (id == -1) {
        $("#groupModalLabel").text("New Group");
        var group = {}
    } else {
        $("#groupModalLabel").text("Edit Group");
        api.groupId.get(id)
            .done(function (group) {
                $("#name").val(group.name)
                setTagInput("#tags", group.tags)
                targetRows = []
                $.each(group.targets, function (i, record) {
                  targetRows.push([
                      escapeHtml(record.first_name),
                      escapeHtml(record.last_name),
                      escapeHtml(record.email),
                      escapeHtml(record.position),
                      '<span style="cursor:pointer;"><i class="fa fa-trash-o"></i></span>'
                  ])
                });
                targets.DataTable().rows.add(targetRows).draw()
            })
            .fail(function () {
                errorFlash("Error fetching group")
            })
    }
    // Handle file uploads
    $("#csvupload").on('change', function (e) {
        $("#modal\\.flashes").empty()
        var acceptFileTypes = /(csv|txt)$/i
        var files = e.target.files
        $.each(files, function (i, file) {
            if (!acceptFileTypes.test(file.name.split(".").pop())) {
                modalError("Unsupported file extension (use .csv or .txt)")
                return
            }
            var formData = new FormData()
            formData.append('file', file)
            fetch("/api/import/group", {
                method: "POST",
                headers: {
                    'Authorization': 'Bearer ' + user.api_key
                },
                body: formData
            })
                .then(function (response) {
                    return response.json().then(function (data) {
                        if (!response.ok) {
                            throw new Error(data.message || "Error importing group")
                        }
                        return data
                    })
                })
                .then(function (result) {
                    $.each(result, function (i, record) {
                        addTarget(
                            record.first_name,
                            record.last_name,
                            record.email,
                            record.position);
                    });
                    targets.DataTable().draw();
                })
                .catch(function (err) {
                    modalError(err.message)
                })
        })
        // Allow re-selecting the same file(s) without a page reload
        e.target.value = ''
    })
}

var downloadCSVTemplate = function () {
    var csvScope = [{
        'First Name': 'Example',
        'Last Name': 'User',
        'Email': 'foobar@example.com',
        'Position': 'Systems Administrator'
    }]
    var filename = 'group_template.csv'
    var csvString = Papa.unparse(csvScope, {})
    // Prepend a UTF-8 BOM so Excel correctly detects the
    // encoding instead of garbling non-ASCII names
    var csvData = new Blob(['\uFEFF' + csvString], {
        type: 'text/csv;charset=utf-8;'
    });
    if (navigator.msSaveBlob) {
        navigator.msSaveBlob(csvData, filename);
    } else {
        var csvURL = window.URL.createObjectURL(csvData);
        var dlLink = document.createElement('a');
        dlLink.href = csvURL;
        dlLink.setAttribute('download', filename)
        document.body.appendChild(dlLink)
        dlLink.click();
        document.body.removeChild(dlLink)
    }
}


var deleteGroup = function (id, el) {
    var group = groups.find(function (x) {
        return x.id === id
    })
    if (!group) {
        return
    }
    Swal.fire({
        title: "Are you sure?",
        text: "This will delete the group. This can't be undone!",
        icon: "warning",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Delete " + escapeHtml(group.name),
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false,
        preConfirm: function () {
            return new Promise(function (resolve, reject) {
                api.groupId.delete(id)
                    .done(function (msg) {
                        resolve()
                    })
                    .fail(function (data) {
                        reject(data.responseJSON.message)
                    })
            })
        }
    }).then(function (result) {
        if (result.value){
            $(el).closest('table').DataTable().row($(el).closest('tr')).remove().draw(false)
            Swal.fire(
                'Group Deleted!',
                'This group has been deleted!',
                'success'
            );
        }
    })
}

function addTarget(firstNameInput, lastNameInput, emailInput, positionInput) {
    // Create new data row.
    var email = escapeHtml(emailInput).toLowerCase();
    var newRow = [
        escapeHtml(firstNameInput),
        escapeHtml(lastNameInput),
        email,
        escapeHtml(positionInput),
        '<span style="cursor:pointer;"><i class="fa fa-trash-o"></i></span>'
    ];

    // Check table to see if email already exists.
    var targetsTable = targets.DataTable();
    var existingRowIndex = targetsTable
        .column(2, {
            order: "index"
        }) // Email column has index of 2
        .data()
        .indexOf(email);
    // Update or add new row as necessary.
    if (existingRowIndex >= 0) {
        targetsTable
            .row(existingRowIndex, {
                order: "index"
            })
            .data(newRow);
    } else {
        targetsTable.row.add(newRow);
    }
}

function load() {
    $("#groupTable").hide()
    $("#emptyMessage").hide()
    $("#loading").show()
    api.groups.summary()
        .done(function (response) {
            $("#loading").hide()
            if (response.total > 0) {
                groups = response.groups
                $("#emptyMessage").hide()
                $("#groupTable").show()
                var $tagFilter = buildTagFilter(collectTags(groups))
                var groupTable = $("#groupTable").DataTable({
                    destroy: true,
                    columnDefs: [{
                        orderable: false,
                        targets: "no-sort"
                    }],
                    layout: tableLayout($tagFilter)
                });
                groupTable.clear();
                groupRows = []
                $.each(groups, function (i, group) {
                    groupRows.push([
                        escapeHtml(group.name),
                        renderTagChips(group.tags),
                        escapeHtml(group.num_targets),
                        moment(group.modified_date).format('MMM D, YYYY h:mm a'),
                        (canModifyObjects() ? "<div class='pull-right'><button class='btn btn-sm btn-primary edit_button' data-id='" + group.id + "' data-bs-toggle='modal' data-bs-backdrop='static' data-bs-target='#modal'>\
                    <i class='fa fa-pencil'></i>\
                    </button>\
                    <button class='btn btn-sm btn-danger delete_button' data-id='" + group.id + "'>\
                    <i class='fa fa-trash-o'></i>\
                    </button></div>" : "")
                    ])
                })
                groupTable.rows.add(groupRows).draw()
                wireTagFilter($tagFilter, groupTable)
                loadTagSuggestions()
            } else {
                $("#emptyMessage").show()
            }
        })
        .fail(function () {
            errorFlash("Error fetching groups")
        })
}

$(document).ready(function () {
    load()
    // Event handlers are bound here instead of inline onclick attributes,
    // which the Content-Security-Policy does not allow.
    $("#new_button").on("click", function () {
        edit(-1)
    });
    $("#groupTable").on("click", ".edit_button", function () {
        edit($(this).data("id"))
    });
    $("#groupTable").on("click", ".delete_button", function () {
        deleteGroup($(this).data("id"), this)
    });
    // Setup the event listeners
    // Handle manual additions
    $("#targetForm").submit(function () {
        // Validate the form data
        var targetForm = document.getElementById("targetForm")
        if (!targetForm.checkValidity()) {
            targetForm.reportValidity()
            return
        }
        addTarget(
            $("#firstName").val(),
            $("#lastName").val(),
            $("#email").val(),
            $("#position").val());
        targets.DataTable().draw();

        // Reset user input.
        $("#targetForm>div>input").val('');
        $("#firstName").focus();
        return false;
    });
    // Handle Deletion
    $("#targetsTable").on("click", "span>i.fa-trash-o", function () {
        targets.DataTable()
            .row($(this).parents('tr'))
            .remove()
            .draw();
    });
    $("#modal").on("hide.bs.modal", function () {
        dismiss();
    });
    $("#csv-template").click(downloadCSVTemplate)
});
