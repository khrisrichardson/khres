// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package long declares a name past the limit.
package long

// ThisIdentifierSpellsOutAWholeSentenceAboutWhatItDoesInsteadOfLettingItsDocCommentSayIt is too long.
const ThisIdentifierSpellsOutAWholeSentenceAboutWhatItDoesInsteadOfLettingItsDocCommentSayIt = 1 // want `identifier ThisIdentifierSpellsOutAWholeSentenceAboutWhatItDoesInsteadOfLettingItsDocCommentSayIt is 86 characters, over the limit of 80`
