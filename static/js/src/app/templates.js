var templates = []
var icons = {
    "application/vnd.ms-excel": "fa-file-excel-o",
    "text/plain": "fa-file-text-o",
    "image/gif": "fa-file-image-o",
    "image/png": "fa-file-image-o",
    "application/pdf": "fa-file-pdf-o",
    "application/x-zip-compressed": "fa-file-archive-o",
    "application/x-gzip": "fa-file-archive-o",
    "application/vnd.openxmlformats-officedocument.presentationml.presentation": "fa-file-powerpoint-o",
    "application/vnd.openxmlformats-officedocument.wordprocessingml.document": "fa-file-word-o",
    "application/octet-stream": "fa-file-o",
    "application/x-msdownload": "fa-file-o"
}

// Save attempts to POST to /templates/
function save(idx) {
    var template = {
        attachments: []
    }
    template.name = $("#name").val()
    template.subject = $("#subject").val()
    template.envelope_sender = $("#envelope-sender").val()
    template.html = editors["html_editor"].getData();
    // Fix the URL Scheme added by CKEditor (until we can remove it from the plugin)
    template.html = template.html.replace(/https?:\/\/{{\.URL}}/gi, "{{.URL}}")
    // If the "Add Tracker Image" checkbox is checked, add the tracker
    if ($("#use_tracker_checkbox").prop("checked")) {
        if (template.html.indexOf("{{.Tracker}}") == -1 &&
            template.html.indexOf("{{.TrackingUrl}}") == -1) {
            template.html = template.html.replace("</body>", "{{.Tracker}}</body>")
        }
    } else {
        // Otherwise, remove the tracker
        template.html = template.html.replace("{{.Tracker}}</body>", "</body>")
    }
    template.text = $("#text_editor").val()
    template.tags = getTagInput("#tags")
    // Add the attachments
    $.each($("#attachmentsTable").DataTable().rows().data(), function (i, target) {
        template.attachments.push({
            name: unescapeHtml(target[1]),
            content: unescapeHtml(target[3]),
            type: unescapeHtml(target[4]),
        })
    })

    if (idx != -1) {
        template.id = templates[idx].id
        api.templateId.put(template)
            .done(function (data) {
                successFlash("Template edited successfully!")
                load()
                dismiss()
            })
            .fail(function (data) {
                modalError(data.responseJSON.message)
            })
    } else {
        // Submit the template
        api.templates.post(template)
            .done(function (data) {
                successFlash("Template added successfully!")
                load()
                dismiss()
            })
            .fail(function (data) {
                modalError(data.responseJSON.message)
            })
    }
}

function dismiss() {
    $("#modal\\.flashes").empty()
    $("#attachmentsTable").dataTable().DataTable().clear().draw()
    $("#name").val("")
    $("#subject").val("")
    $("#text_editor").val("")
    clearTagInput("#tags")
    if (editors["html_editor"]) {
        // Force back to WYSIWYG first
        ensureWysiwyg(editors["html_editor"])
        editors["html_editor"].setData(EMPTY_FULL_PAGE_HTML)
    }
    hideModal()
}

var deleteTemplate = function (idx, el) {
    Swal.fire({
        title: "Are you sure?",
        text: "This will delete the template. This can't be undone!",
        icon: "warning",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Delete " + escapeHtml(templates[idx].name),
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false,
        preConfirm: function () {
            return new Promise(function (resolve, reject) {
                api.templateId.delete(templates[idx].id)
                    .done(function (msg) {
                        resolve()
                    })
                    .fail(function (data) {
                        reject(data.responseJSON.message)
                    })
            })
        }
    }).then(function (result) {
        if(result.value) {
            $(el).closest('table').DataTable().row($(el).closest('tr')).remove().draw(false)
            Swal.fire(
                'Template Deleted!',
                'This template has been deleted!',
                'success'
            );
        }
    })
}

function attach(files) {
    attachmentsTable = $("#attachmentsTable").DataTable({
        destroy: true,
        "order": [
            [1, "asc"]
        ],
        columnDefs: [{
            orderable: false,
            targets: "no-sort"
        }, {
            sClass: "datatable_hidden",
            targets: [3, 4]
        }]
    });
    $.each(files, function (i, file) {
        var reader = new FileReader();
        /* Make this a datatable */
        reader.onload = function (e) {
            var icon = icons[file.type] || "fa-file-o"
            // Add the record to the modal
            attachmentsTable.row.add([
                '<i class="fa ' + icon + '"></i>',
                escapeHtml(file.name),
                '<span class="remove-row"><i class="fa fa-trash-o"></i></span>',
                escapeHtml(reader.result.split(",")[1]),
                escapeHtml(file.type || "application/octet-stream")
            ]).draw()
        }
        reader.onerror = function (e) {
            console.log(e)
        }
        reader.readAsDataURL(file)
    })
}

function edit(idx) {
    resetPreviewTabs()
    $("#modalSubmit").unbind('click').click(function () {
        save(idx)
    })
    $("#attachmentUpload").unbind('click').click(function () {
        this.value = null
    })
    createEditor("html_editor", function (editor) {
        $("#attachmentsTable").show()
        attachmentsTable = $('#attachmentsTable').DataTable({
            destroy: true,
            "order": [
                [1, "asc"]
            ],
            columnDefs: [{
                orderable: false,
                targets: "no-sort"
            }, {
                sClass: "datatable_hidden",
                targets: [3, 4]
            }]
        });
        var template = {
            attachments: []
        }
        initTagInput("#tags", "#modal")
        if (idx != -1) {
            $("#templateModalLabel").text("Edit Template")
            template = templates[idx]
            $("#name").val(template.name)
            $("#subject").val(template.subject)
            $("#envelope-sender").val(template.envelope_sender)
            editor.setData(template.html)
            $("#text_editor").val(template.text)
            setTagInput("#tags", template.tags)
            attachmentRows = []
            $.each(template.attachments, function (i, file) {
                var icon = icons[file.type] || "fa-file-o"
                // Add the record to the modal
                attachmentRows.push([
                    '<i class="fa ' + icon + '"></i>',
                    escapeHtml(file.name),
                    '<span class="remove-row"><i class="fa fa-trash-o"></i></span>',
                    escapeHtml(file.content),
                    escapeHtml(file.type || "application/octet-stream")
                ])
            })
            attachmentsTable.rows.add(attachmentRows).draw()
            if (template.html.indexOf("{{.Tracker}}") != -1) {
                $("#use_tracker_checkbox").prop("checked", true)
            } else {
                $("#use_tracker_checkbox").prop("checked", false)
            }

        } else {
            $("#templateModalLabel").text("New Template")

            editor.setData(EMPTY_FULL_PAGE_HTML)
        }
        // Handle Deletion
        $("#attachmentsTable").unbind('click').on("click", "span>i.fa-trash-o", function () {
            attachmentsTable.row($(this).parents('tr'))
                .remove()
                .draw();
        })
    })
}

function copy(idx) {
    resetPreviewTabs()
    $("#modalSubmit").unbind('click').click(function () {
        save(-1)
    })
    $("#attachmentUpload").unbind('click').click(function () {
        this.value = null
    })
    createEditor("html_editor", function (editor) {
        $("#attachmentsTable").show()
        attachmentsTable = $('#attachmentsTable').DataTable({
            destroy: true,
            "order": [
                [1, "asc"]
            ],
            columnDefs: [{
                orderable: false,
                targets: "no-sort"
            }, {
                sClass: "datatable_hidden",
                targets: [3, 4]
            }]
        });
        var template = {
            attachments: []
        }
        template = templates[idx]
        initTagInput("#tags", "#modal")
        $("#name").val("Copy of " + template.name)
        $("#subject").val(template.subject)
        $("#envelope-sender").val(template.envelope_sender)
        editor.setData(template.html)
        $("#text_editor").val(template.text)
        setTagInput("#tags", template.tags)
        $.each(template.attachments, function (i, file) {
            var icon = icons[file.type] || "fa-file-o"
            // Add the record to the modal
            attachmentsTable.row.add([
                '<i class="fa ' + icon + '"></i>',
                escapeHtml(file.name),
                '<span class="remove-row"><i class="fa fa-trash-o"></i></span>',
                escapeHtml(file.content),
                escapeHtml(file.type || "application/octet-stream")
            ]).draw()
        })
        // Handle Deletion
        $("#attachmentsTable").unbind('click').on("click", "span>i.fa-trash-o", function () {
            attachmentsTable.row($(this).parents('tr'))
                .remove()
                .draw();
        })
        if (template.html.indexOf("{{.Tracker}}") != -1) {
            $("#use_tracker_checkbox").prop("checked", true)
        } else {
            $("#use_tracker_checkbox").prop("checked", false)
        }
    })
}

function importEmail() {
    raw = $("#email_content").val()
    convert_links = $("#convert_links_checkbox").prop("checked")
    if (!raw) {
        modalError("No Content Specified!")
    } else {
        api.import_email({
                content: raw,
                convert_links: convert_links
            })
            .done(function (data) {
                $("#text_editor").val(data.text)
                editors["html_editor"].setData(data.html)
                $("#subject").val(data.subject)
                // If the HTML is provided, let's open that view in the editor
                if (data.html) {
                    ensureWysiwyg(editors["html_editor"])
                    $('.nav-tabs a[href="#html"]').click()
                }
                hideModal("#importEmailModal")
            })
            .fail(function (data) {
                modalError(data.responseJSON.message)
            })
    }
}

function load() {
    $("#templateTable").hide()
    $("#emptyMessage").hide()
    $("#loading").show()
    api.templates.get()
        .done(function (ts) {
            templates = ts
            $("#loading").hide()
            if (templates.length > 0) {
                $("#templateTable").show()
                var $tagFilter = buildTagFilter(collectTags(templates))
                templateTable = $("#templateTable").DataTable({
                    destroy: true,
                    columnDefs: [{
                        orderable: false,
                        targets: "no-sort"
                    }],
                    layout: tableLayout($tagFilter)
                });
                templateTable.clear()
                templateRows = []
                $.each(templates, function (i, template) {
                    templateRows.push([
                        escapeHtml(template.name),
                        renderTagChips(template.tags),
                        moment(template.modified_date).format('MMM D, YYYY h:mm a'),
                        (canModifyObjects() ? "<div class='pull-right'><span data-bs-toggle='modal' data-bs-backdrop='static' data-bs-target='#modal'><button class='btn btn-sm btn-primary edit_button' data-idx='" + i + "' data-bs-toggle='tooltip' data-bs-placement='left' title='Edit Template'>\
                    <i class='fa fa-pencil'></i>\
                    </button></span>\
		    <span data-bs-toggle='modal' data-bs-target='#modal'><button class='btn btn-sm btn-primary copy_button' data-idx='" + i + "' data-bs-toggle='tooltip' data-bs-placement='left' title='Copy Template'>\
                    <i class='fa fa-copy'></i>\
                    </button></span>\
                    <button class='btn btn-sm btn-danger delete_button' data-idx='" + i + "' data-bs-toggle='tooltip' data-bs-placement='left' title='Delete Template'>\
                    <i class='fa fa-trash-o'></i>\
                    </button></div>" : "")
                    ])
                })
                templateTable.rows.add(templateRows).draw()
                wireTagFilter($tagFilter, templateTable)
                loadTagSuggestions()
                initTooltips()
                openItemFromQuery(templates, edit)
            } else {
                $("#emptyMessage").show()
            }
        })
        .fail(function () {
            $("#loading").hide()
            errorFlash("Error fetching templates")
        })
}

$(document).ready(function () {
    // Setup multiple modals
    // Code based on http://miles-by-motorcycle.com/static/bootstrap-modal/index.html
    $('.modal').on('hidden.bs.modal', function (event) {
        $(this).removeClass('fv-modal-stack');
        $('body').data('fv_open_modals', $('body').data('fv_open_modals') - 1);
    });
    $('.modal').on('shown.bs.modal', function (event) {
        // Keep track of the number of open modals
        if (typeof ($('body').data('fv_open_modals')) == 'undefined') {
            $('body').data('fv_open_modals', 0);
        }
        // if the z-index of this modal has been set, ignore.
        if ($(this).hasClass('fv-modal-stack')) {
            return;
        }
        $(this).addClass('fv-modal-stack');
        // Increment the number of open modals
        $('body').data('fv_open_modals', $('body').data('fv_open_modals') + 1);
        // Setup the appropriate z-index
        $(this).css('z-index', 1040 + (10 * $('body').data('fv_open_modals')));
        $('.modal-backdrop').not('.fv-modal-stack').css('z-index', 1039 + (10 * $('body').data('fv_open_modals')));
        $('.modal-backdrop').not('fv-modal-stack').addClass('fv-modal-stack');
    });
    $.fn.modal.Constructor.prototype.enforceFocus = function () {
        $(document)
            .off('focusin.bs.modal') // guard against infinite focus loop
            .on('focusin.bs.modal', $.proxy(function (e) {
                if (
                    this.$element[0] !== e.target && !this.$element.has(e.target).length
                    // CKEditor compatibility fix start.
                    &&
                    !$(e.target).closest('.cke_dialog, .cke').length
                    // CKEditor compatibility fix end.
                ) {
                    this.$element.trigger('focus');
                }
            }, this));
    };
    // Scrollbar fix - https://stackoverflow.com/questions/19305821/multiple-modals-overlay
    $(document).on('hidden.bs.modal', '.modal', function () {
        $('.modal:visible').length && $(document.body).addClass('modal-open');
    });
    $('#modal').on('hidden.bs.modal', function (event) {
        dismiss()
    });
    // Event handlers are bound here instead of inline onclick attributes,
    // which the Content-Security-Policy does not allow.
    $("#new_button").on("click", function () {
        edit(-1)
    });
    $("#attachmentUpload").on("change", function () {
        attach(this.files)
    });
    $("#importEmailSubmit").on("click", importEmail);
    $("#templateTable").on("click", ".edit_button", function () {
        edit($(this).data("idx"))
    });
    $("#templateTable").on("click", ".copy_button", function () {
        copy($(this).data("idx"))
    });
    $("#templateTable").on("click", ".delete_button", function () {
        deleteTemplate($(this).data("idx"), this)
    });
    $("#importEmailModal").on('hidden.bs.modal', function (event) {
        $("#email_content").val("")
    })
    load()

})
