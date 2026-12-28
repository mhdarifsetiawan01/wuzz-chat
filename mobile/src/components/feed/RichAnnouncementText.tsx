import React, { useMemo, useState } from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { ColorTokens, spacing, useThemedStyles } from '../../theme';
import { parseRichAnnouncementBlocks, type RichInlineSpan } from '../../utils/officialAnnouncement';
import { useI18n } from '../../i18n';

interface Props {
  content: string;
  expandAll?: boolean;
}

const MAX_COLLAPSED_BLOCKS = 6;

export const RichAnnouncementText: React.FC<Props> = React.memo(({ content, expandAll = false }) => {
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const [expanded, setExpanded] = useState(expandAll);

  const blocks = useMemo(() => parseRichAnnouncementBlocks(content), [content]);
  const isTruncatable = !expandAll && blocks.length > MAX_COLLAPSED_BLOCKS;
  const visibleBlocks = isTruncatable && !expanded ? blocks.slice(0, MAX_COLLAPSED_BLOCKS) : blocks;

  const renderSpans = (spans: RichInlineSpan[]) =>
    spans.map((s, idx) => {
      if (s.type === 'bold') {
        return (
          <Text key={idx} style={styles.bold}>
            {s.text}
          </Text>
        );
      }
      if (s.type === 'italic') {
        return (
          <Text key={idx} style={styles.italic}>
            {s.text}
          </Text>
        );
      }
      return <React.Fragment key={idx}>{s.text}</React.Fragment>;
    });

  return (
    <View style={styles.container}>
      {visibleBlocks.map((b, idx) => {
        if (b.type === 'heading') {
          return (
            <Text key={idx} style={styles.heading}>
              {renderSpans(b.spans)}
            </Text>
          );
        }
        if (b.type === 'bullet') {
          return (
            <View key={idx} style={styles.listRow}>
              <Text style={styles.bulletMark}>•</Text>
              <Text style={styles.bodyText}>{renderSpans(b.spans)}</Text>
            </View>
          );
        }
        if (b.type === 'numbered') {
          return (
            <View key={idx} style={styles.listRow}>
              <Text style={styles.numberMark}>{b.index}.</Text>
              <Text style={styles.bodyText}>{renderSpans(b.spans)}</Text>
            </View>
          );
        }
        return (
          <Text key={idx} style={styles.bodyText}>
            {renderSpans(b.spans)}
          </Text>
        );
      })}

      {isTruncatable && (
        <TouchableOpacity onPress={() => setExpanded((prev) => !prev)} activeOpacity={0.7}>
          <Text style={styles.toggleText}>
            {expanded ? t('feed.official.showLess') : t('feed.official.readMore')}
          </Text>
        </TouchableOpacity>
      )}
    </View>
  );
});

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    container: {
      gap: 6,
    },
    heading: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.textPrimary,
      lineHeight: 22,
      marginTop: 2,
    },
    bodyText: {
      flex: 1,
      fontSize: 14.5,
      color: colors.textPrimary,
      lineHeight: 22,
    },
    bold: {
      fontWeight: '700',
      color: colors.textPrimary,
    },
    italic: {
      fontStyle: 'italic',
      color: colors.textSecondary,
    },
    listRow: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      paddingLeft: spacing.xs,
      gap: 8,
    },
    bulletMark: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.accentPrimary,
      lineHeight: 22,
    },
    numberMark: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.accentPrimary,
      lineHeight: 22,
      minWidth: 18,
    },
    toggleText: {
      fontSize: 13.5,
      fontWeight: '600',
      color: colors.accentPrimary,
      marginTop: 2,
    },
  });
