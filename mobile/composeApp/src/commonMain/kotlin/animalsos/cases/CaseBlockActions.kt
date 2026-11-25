package animalsos.cases

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import animalsos.report.ActionButton
import animalsos.resources.*
import org.jetbrains.compose.resources.stringResource

@Composable
internal fun BlockParticipantAction(controller: CaseBlockController, source: CaseBlockSource) {
    val state by controller.state.collectAsState()
    if (state?.status?.working == true || state?.status?.retryable == true) return
    val candidate = controller.candidate(source) ?: return
    var confirming by remember(controller, candidate) { mutableStateOf(false) }
    ActionButton(stringResource(Res.string.block_participant), "case_block_participant") { confirming = true }
    if (confirming) {
        Dialog(onDismissRequest = { confirming = false }) {
            Column(
                Modifier.background(Color.White, RoundedCornerShape(16.dp)).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                BrowserTitle(stringResource(Res.string.block_participant_question))
                BrowserText(stringResource(Res.string.block_participant_effect))
                ActionButton(stringResource(Res.string.block_confirm), "case_block_confirm") {
                    confirming = false
                    controller.block(candidate)
                }
                ActionButton(stringResource(Res.string.block_cancel), "case_block_cancel") { confirming = false }
            }
        }
    }
}

@Composable
internal fun CaseBlockNotice(controller: CaseBlockController, ownerId: String) {
    val state by controller.state.collectAsState()
    val status = state?.takeIf { it.ownerId == ownerId }?.status ?: return
    Column(
        Modifier.fillMaxWidth().background(Color.White).padding(horizontal = 16.dp, vertical = 8.dp)
            .testTag("case_block_notice"),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        BrowserText(stringResource(when (status) {
            CaseBlockStatus.Blocking -> Res.string.block_pending
            CaseBlockStatus.Unblocking -> Res.string.unblock_pending
            CaseBlockStatus.RetryBlock -> Res.string.block_unknown
            CaseBlockStatus.RetryUnblock -> Res.string.unblock_unknown
            CaseBlockStatus.Blocked -> Res.string.block_applied
            CaseBlockStatus.Unblocked -> Res.string.block_removed
            CaseBlockStatus.Changed -> Res.string.block_state_changed
            CaseBlockStatus.BlockFailed -> Res.string.block_failed
            CaseBlockStatus.UnblockFailed -> Res.string.unblock_failed
        }))
        if (!status.working) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (status == CaseBlockStatus.Blocked) {
                    Box(Modifier.weight(1f)) {
                        ActionButton(stringResource(Res.string.block_remove), "case_unblock_participant") {
                            controller.unblock(ownerId)
                        }
                    }
                }
                Box(Modifier.weight(1f)) {
                    if (status.retryable) {
                        ActionButton(stringResource(Res.string.case_retry), "case_block_retry") {
                            controller.retry(ownerId)
                        }
                    } else {
                        ActionButton(stringResource(Res.string.block_dismiss), "case_block_dismiss") {
                            controller.dismiss(ownerId)
                        }
                    }
                }
            }
        }
    }
}
